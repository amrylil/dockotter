// Package apperr describes failures in terms of the application, so that business rules can say what
// went wrong without knowing about HTTP. Package httpx turns them into responses.
package apperr

// Kind tells whose fault an error is and what the client can do about it.
type Kind int

const (
	KindInternal Kind = iota
	KindInvalid
	KindUnauthorized
	KindForbidden
	KindNotFound
	KindConflict
	KindUnavailable
	KindUpstream
)

// Error carries a message that is safe to show to the user. The cause, if any, is only for the log.
type Error struct {
	Kind    Kind
	Message string
	cause   error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return e.Message + ": " + e.cause.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.cause }

// Invalid reports input that breaks a rule.
func Invalid(message string) error { return &Error{Kind: KindInvalid, Message: message} }

// Unauthorized reports missing or wrong credentials.
func Unauthorized(message string) error { return &Error{Kind: KindUnauthorized, Message: message} }

// Forbidden reports something that the panel itself is not allowed to do, such as reading a folder.
func Forbidden(message string) error { return &Error{Kind: KindForbidden, Message: message} }

// NotFound reports that the requested thing does not exist.
func NotFound(message string) error { return &Error{Kind: KindNotFound, Message: message} }

// Conflict reports a request that clashes with existing data.
func Conflict(message string) error { return &Error{Kind: KindConflict, Message: message} }

// Unavailable reports that something needed for the request is not running.
func Unavailable(message string) error { return &Error{Kind: KindUnavailable, Message: message} }

// Upstream reports that another service, such as a domain provider, refused or failed.
func Upstream(message string) error { return &Error{Kind: KindUpstream, Message: message} }

// Internal reports a failure that is not the user's fault. cause is logged, never shown.
func Internal(message string, cause error) error {
	return &Error{Kind: KindInternal, Message: message, cause: cause}
}
