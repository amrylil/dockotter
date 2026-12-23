// Package auth signs users in and out and protects the routes that need a session.
package auth

import (
	"context"
	"database/sql"
	"errors"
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
