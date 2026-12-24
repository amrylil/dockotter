package auth

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
)

const (
	recoveryCodes = 10
	// Someone who knows the password still has to guess the code, so this is stricter than the
	// limit for passwords. It counts per user, because an attacker can change addresses.
	codeLimit  = 10
	codeWindow = 15 * time.Minute
)

// errCodeRequired means that the password is right, but the user must also send a code.
var errCodeRequired = apperr.Unauthorized("two-factor code required")

const wrongCodeMessage = "invalid or already used two-factor code"

// tooManyCodesError refuses a code without checking it.
type tooManyCodesError struct{ retryAfter time.Duration }

func (tooManyCodesError) Error() string {
	return "too many two-factor attempts, please try again later"
}

// TwoFactorStatus tells whether a user signs in with a code.
type TwoFactorStatus struct {
	Enabled           bool `json:"enabled"`
	RecoveryCodesLeft int  `json:"recovery_codes_left"`
}

// TwoFactorSetup is what an authenticator app needs. It is shown once.
type TwoFactorSetup struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
}

// TwoFactor returns the two-factor status of user.
func (s *Service) TwoFactor(ctx context.Context, user *db.User) (TwoFactorStatus, error) {
	if !user.TOTPEnabled {
		return TwoFactorStatus{}, nil
	}
	left, err := db.CountRecoveryCodes(ctx, s.db, user.ID)
	return TwoFactorStatus{Enabled: true, RecoveryCodesLeft: left}, err
}

// SetupTwoFactor creates a secret for user. Signing in does not change until EnableTwoFactor. It
// asks for the password, so that a stolen session cannot lock the user out.
func (s *Service) SetupTwoFactor(ctx context.Context, user *db.User, password, host string) (*TwoFactorSetup, error) {
	if err := checkPassword(user, password); err != nil {
		return nil, err
	}
	secret, err := randomBase32(20)
	if err != nil {
		return nil, err
	}
	enc, err := crypto.Encrypt(secret, s.cfg.MasterKey)
	if err != nil {
		return nil, err
	}
	err = db.SetPendingTOTP(ctx, s.db, user.ID, enc)
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.Conflict("two-factor authentication is already on")
	}
	if err != nil {
		return nil, err
	}
	// The host tells several panels apart in the app.
	return &TwoFactorSetup{Secret: secret, URI: totpURI(secret, user.Username+"@"+host)}, nil
}

// EnableTwoFactor turns on two-factor sign-in once user proves with a code that the app works. It
// returns the recovery codes, which cannot be read again, and ends all sessions except that of token.
func (s *Service) EnableTwoFactor(ctx context.Context, user *db.User, token, code string) ([]string, error) {
	if user.TOTPEnabled {
		return nil, apperr.Conflict("two-factor authentication is already on")
	}
	if user.TOTPSecretEnc == "" {
		return nil, apperr.Conflict("set up two-factor authentication first")
	}
	if err := s.countCode(user); err != nil {
		return nil, err
	}
	step, ok, err := s.matchCode(user, cleanCode(code))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.Invalid(wrongCodeMessage)
	}

	codes := make([]string, recoveryCodes)
	hashes := make([]string, recoveryCodes)
	for i := range codes {
		raw, err := randomBase32(10)
		if err != nil {
			return nil, err
		}
		codes[i] = raw[:4] + "-" + raw[4:8] + "-" + raw[8:12] + "-" + raw[12:]
		hashes[i] = crypto.HashToken(raw)
	}
	err = db.EnableTOTP(ctx, s.db, user.ID, user.TOTPSecretEnc, step, hashes, crypto.HashToken(token))
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.Conflict("set up two-factor authentication first")
	}
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// DisableTwoFactor turns off two-factor sign-in for a user who has both the password and a code.
func (s *Service) DisableTwoFactor(ctx context.Context, user *db.User, password, code string) error {
	if err := checkPassword(user, password); err != nil {
		return err
	}
	if !user.TOTPEnabled {
		return nil
	}
	ok, err := s.useCode(ctx, user, code)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.Invalid(wrongCodeMessage)
	}
	return db.DisableTOTP(ctx, s.db, user.ID)
}

// useCode accepts a code of the app or a recovery code of user, each only once.
func (s *Service) useCode(ctx context.Context, user *db.User, code string) (bool, error) {
	if err := s.countCode(user); err != nil {
		return false, err
	}
	code = cleanCode(code)
	if !isTOTPCode(code) {
		return db.UseRecoveryCode(ctx, s.db, user.ID, crypto.HashToken(code))
	}
	step, ok, err := s.matchCode(user, code)
	if err != nil || !ok {
		return false, err
	}
	return db.UseTOTPStep(ctx, s.db, user.ID, step)
}

func (s *Service) matchCode(user *db.User, code string) (int64, bool, error) {
	secret, err := crypto.Decrypt(user.TOTPSecretEnc, s.cfg.MasterKey)
	if err != nil {
		return 0, false, apperr.Internal("failed to read the two-factor secret", err)
	}
	return matchTOTP(secret, code, s.now())
}

func (s *Service) countCode(user *db.User) error {
	if ok, retryAfter := s.codeLimiter.Allow(strconv.FormatInt(user.ID, 10)); !ok {
		return tooManyCodesError{retryAfter}
	}
	return nil
}
