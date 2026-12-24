package auth

import (
	"unicode/utf8"

	"github.com/amrylil/dockpilot/internal/apperr"
)

const (
	minPasswordChars = 12
	maxPasswordBytes = 72 // bcrypt accepts no more than this
)

func validateNewPassword(current, next string) error {
	switch {
	case current == "" || next == "":
		return apperr.Invalid("current and new password are required")
	case utf8.RuneCountInString(next) < minPasswordChars:
		return apperr.Invalid("new password must have at least 12 characters")
	case len(next) > maxPasswordBytes:
		return apperr.Invalid("new password must not be longer than 72 bytes")
	case next == current:
		return apperr.Invalid("new password must differ from the current one")
	}
	return nil
}
