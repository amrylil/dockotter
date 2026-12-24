package db

import (
	"context"
	"database/sql"
	"fmt"
)

// SetPendingTOTP stores the encrypted secret of a user who has not enabled two-factor sign-in yet.
// It returns ErrNotFound if it is already enabled.
func SetPendingTOTP(ctx context.Context, database *sql.DB, userID int64, secretEnc string) error {
	ok, err := changedOne(database.ExecContext(ctx, `
		UPDATE users SET totp_secret_enc = ?, totp_last_step = 0 WHERE id = ? AND totp_enabled = 0
	`, secretEnc, userID))
	if err != nil {
		return fmt.Errorf("store two-factor secret: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// EnableTOTP turns on two-factor sign-in with the pending secret secretEnc, stores the recovery
// codes, and ends the user's other sessions. It returns ErrNotFound if the secret is not pending
// anymore.
func EnableTOTP(ctx context.Context, database *sql.DB, userID int64, secretEnc string, step int64, codeHashes []string, keepTokenHash string) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin enabling two-factor: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	ok, err := changedOne(tx.ExecContext(ctx, `
		UPDATE users SET totp_enabled = 1, totp_last_step = ?
		WHERE id = ? AND totp_enabled = 0 AND totp_secret_enc = ?
	`, step, userID, secretEnc))
	if err != nil {
		return fmt.Errorf("enable two-factor: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("clear recovery codes: %w", err)
	}
	for _, hash := range codeHashes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?)`, userID, hash); err != nil {
			return fmt.Errorf("store recovery code: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, keepTokenHash); err != nil {
		return fmt.Errorf("end sessions: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit two-factor: %w", err)
	}
	return nil
}

// DisableTOTP turns off two-factor sign-in and deletes its secret and recovery codes.
func DisableTOTP(ctx context.Context, database *sql.DB, userID int64) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin disabling two-factor: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET totp_enabled = 0, totp_secret_enc = '', totp_last_step = 0 WHERE id = ?
	`, userID); err != nil {
		return fmt.Errorf("disable two-factor: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("delete recovery codes: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit two-factor: %w", err)
	}
	return nil
}

// UseTOTPStep records that the code of a time step was used. It reports false if that code or a
// newer one was used before.
func UseTOTPStep(ctx context.Context, database *sql.DB, userID, step int64) (bool, error) {
	ok, err := changedOne(database.ExecContext(ctx, `
		UPDATE users SET totp_last_step = ? WHERE id = ? AND totp_enabled = 1 AND totp_last_step < ?
	`, step, userID, step))
	if err != nil {
		return false, fmt.Errorf("use two-factor code: %w", err)
	}
	return ok, nil
}

// UseRecoveryCode deletes a recovery code and reports whether it existed.
func UseRecoveryCode(ctx context.Context, database *sql.DB, userID int64, codeHash string) (bool, error) {
	ok, err := changedOne(database.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?`, userID, codeHash))
	if err != nil {
		return false, fmt.Errorf("use recovery code: %w", err)
	}
	return ok, nil
}

// CountRecoveryCodes returns how many recovery codes a user has left.
func CountRecoveryCodes(ctx context.Context, database *sql.DB, userID int64) (int, error) {
	var n int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_codes WHERE user_id = ?`, userID).Scan(&n); err != nil {
		return 0, fmt.Errorf("count recovery codes: %w", err)
	}
	return n, nil
}

func changedOne(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
