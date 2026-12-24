// Package auth signs users in and out and protects the routes that need a session.
package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
)

// Service manages sessions.
type Service struct {
	db  *sql.DB
	cfg *config.Config
}

// NewService returns a Service.
func NewService(database *sql.DB, cfg *config.Config) *Service {
	return &Service{db: database, cfg: cfg}
}

// Session is a new session. Only the hash of its token is stored.
type Session struct {
	User      *db.User
	Token     string
	ExpiresAt time.Time
}

var errWrongLogin = apperr.Unauthorized("invalid username or password")

// Login checks the credentials and starts a session.
func (s *Service) Login(ctx context.Context, username, password string) (*Session, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, apperr.Invalid("username and password are required")
	}
	user, err := db.GetUserByUsername(ctx, s.db, username)
	if errors.Is(err, db.ErrNotFound) {
		return nil, errWrongLogin
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, errWrongLogin
	}

	now := time.Now().UTC()
	_ = db.DeleteExpiredSessions(ctx, s.db, now)

	token, err := crypto.RandomHex(32)
	if err != nil {
		return nil, apperr.Internal("failed to create session", err)
	}
	session := &Session{User: user, Token: token, ExpiresAt: now.Add(s.cfg.SessionTTL)}
	if err := db.CreateSession(ctx, s.db, user.ID, crypto.HashToken(token), session.ExpiresAt); err != nil {
		return nil, apperr.Internal("failed to create session", err)
	}
	return session, nil
}

// Logout ends the session of token, if there is one.
func (s *Service) Logout(ctx context.Context, token string) {
	_ = db.DeleteSessionByTokenHash(ctx, s.db, crypto.HashToken(token))
}

// User returns the user whose session token is.
func (s *Service) User(ctx context.Context, token string) (*db.User, error) {
	user, err := db.GetUserBySessionTokenHash(ctx, s.db, crypto.HashToken(token), time.Now().UTC())
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.Unauthorized("invalid or expired session")
	}
	return user, err
}

// ChangePassword replaces the password of user, who must know the current one, and ends all their
// sessions except the one of token.
func (s *Service) ChangePassword(ctx context.Context, user *db.User, token, current, next string) error {
	if err := validateNewPassword(current, next); err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(current)) != nil {
		// Not Unauthorized: the session is still valid, and the web UI signs out on status 401.
		return apperr.Invalid("current password is incorrect")
	}
	return setPassword(ctx, s.db, user.ID, next, crypto.HashToken(token))
}

// ResetPassword gives a user a random password without knowing the current one, and ends all their
// sessions. It is meant for the command line only. username may be empty if there is a single user.
func ResetPassword(ctx context.Context, database *sql.DB, username string) (name, password string, err error) {
	if username = strings.TrimSpace(username); username == "" {
		names, err := db.ListUsernames(ctx, database)
		if err != nil {
			return "", "", err
		}
		switch len(names) {
		case 0:
			return "", "", errors.New("there are no users yet; start the panel with PANEL_ADMIN_USER and PANEL_ADMIN_PASS to create the first one")
		case 1:
			username = names[0]
		default:
			return "", "", fmt.Errorf("choose a user with --user: %s", strings.Join(names, ", "))
		}
	}
	user, err := db.GetUserByUsername(ctx, database, username)
	if errors.Is(err, db.ErrNotFound) {
		return "", "", fmt.Errorf("user %q not found", username)
	}
	if err != nil {
		return "", "", err
	}
	if password, err = crypto.RandomHex(12); err != nil {
		return "", "", err
	}
	if err := setPassword(ctx, database, user.ID, password, ""); err != nil {
		return "", "", err
	}
	return user.Username, password, nil
}

func setPassword(ctx context.Context, database *sql.DB, userID int64, password, keepTokenHash string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return apperr.Internal("failed to change password", err)
	}
	if err := db.UpdateUserPassword(ctx, database, userID, string(hash), keepTokenHash); err != nil {
		return apperr.Internal("failed to change password", err)
	}
	return nil
}
