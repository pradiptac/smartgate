// Package apperr defines errors that are safe to show to a client. Any other error is
// reported as INTERNAL and its text goes only to the log.
package apperr

import "net/http"

// Error is an expected failure with a stable code.
type Error struct {
	Status  int
	Code    string
	Message string
	// Fields maps a request field to what is wrong with it.
	Fields map[string]string
}

func (e *Error) Error() string { return e.Code }

// New returns an error with the given HTTP status, stable code and message.
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// Errors that several packages return.
var (
	Unauthenticated = New(http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to continue.")
	Forbidden       = New(http.StatusForbidden, "FORBIDDEN", "You do not have permission to do this.")
	MFARequired     = New(http.StatusForbidden, "MFA_REQUIRED", "Complete two-step verification to continue.")
	NotFound        = New(http.StatusNotFound, "NOT_FOUND", "The requested item was not found.")
	RateLimited     = New(http.StatusTooManyRequests, "RATE_LIMITED", "Too many attempts. Wait a few minutes and try again.")
)

// Conflict reports that the current state does not allow the request.
func Conflict(code, message string) *Error { return New(http.StatusConflict, code, message) }

// Problems collects what is wrong with a request.
type Problems map[string]string

// Check records a problem unless ok is true.
func (p Problems) Check(ok bool, field, message string) {
	if _, exists := p[field]; !ok && !exists {
		p[field] = message
	}
}

// Err returns nil when nothing was recorded.
func (p Problems) Err() error {
	if len(p) == 0 {
		return nil
	}
	return &Error{Status: http.StatusUnprocessableEntity, Code: "INVALID_REQUEST", Message: "Some details need to be corrected.", Fields: p}
}
