// Package apperr defines errors that are safe to show to a client. Any other error is
// reported as INTERNAL and its text goes only to the log.
package apperr

import (
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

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

// Text tidies the spaces in a line of text, and records a problem if it is empty, too
// long, or holds line breaks or other characters that cannot be seen.
func (p Problems) Text(field, value string, limit int) string {
	value = strings.TrimSpace(value)
	p.Check(utf8.ValidString(value) && !strings.ContainsFunc(value, unicode.IsControl), field, "Remove line breaks and hidden characters.")
	value = strings.Join(strings.Fields(value), " ")
	p.Check(value != "", field, "This cannot be empty.")
	p.Check(utf8.RuneCountInString(value) <= limit, field, "Use up to "+strconv.Itoa(limit)+" characters.")
	return value
}

// OptionalText is Text for something that may be left out. Blank text counts as left out.
func (p Problems) OptionalText(field string, value *string, limit int) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	text := p.Text(field, *value, limit)
	return &text
}

// Err returns nil when nothing was recorded.
func (p Problems) Err() error {
	if len(p) == 0 {
		return nil
	}
	return &Error{Status: http.StatusUnprocessableEntity, Code: "INVALID_REQUEST", Message: "Some details need to be corrected.", Fields: p}
}
