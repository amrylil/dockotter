package backup

import (
	"unicode/utf8"

	"github.com/amrylil/dockpilot/internal/apperr"
)

const minPasswordLength = 12

func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordLength {
		return apperr.Invalid("backup password must have at least 12 characters")
	}
	return nil
}
