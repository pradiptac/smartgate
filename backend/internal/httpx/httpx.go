// Package httpx holds the HTTP conventions that every endpoint shares.
package httpx

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
)

const maxBodyBytes = 64 << 10

// Handler is an HTTP handler that may return an error.
type Handler func(http.ResponseWriter, *http.Request) error

// ServeHTTP runs the handler and turns its error into a response.
func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h(w, r); err != nil {
		WriteError(w, r, err)
	}
}

type errorBody struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	RequestID string            `json:"request_id"`
	Fields    map[string]string `json:"fields,omitempty"`
}

// WriteError sends an error envelope. The text of an unexpected error is only logged.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var known *apperr.Error
	if !errors.As(err, &known) {
		slog.ErrorContext(r.Context(), "request failed", "error", err, "path", RoutePattern(r))
		known = apperr.New(http.StatusInternalServerError, "INTERNAL", "Something went wrong on our side. Try again.")
	}
	body := errorBody{Code: known.Code, Message: known.Message, RequestID: audit.RequestFrom(r.Context()).ID, Fields: known.Fields}
	WriteJSON(w, known.Status, map[string]errorBody{"error": body})
}

// WriteJSON sends a JSON response.
func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("response not written", "error", err)
	}
}

// DecodeJSON reads the request body. Unknown fields are an error: a client that sends
// "verified": true or "tenant_id" should learn that it has no effect.
func DecodeJSON(w http.ResponseWriter, r *http.Request, into any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(into)
	if err == nil {
		if _, extra := decoder.Token(); extra != io.EOF {
			err = errors.New("more than one value")
		}
	}
	if err == nil {
		return nil
	}
	if errors.As(err, new(*http.MaxBytesError)) {
		return apperr.New(http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "The request is too large.")
	}
	return apperr.New(http.StatusBadRequest, "MALFORMED_REQUEST", "The request body is not valid.")
}

// PathID reads a UUID from the path. A malformed ID is reported as not found.
func PathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperr.NotFound
	}
	return id, nil
}

// RoutePattern returns the matched route, such as /admin/roles/{id}, which unlike the
// path never holds a token or other personal value.
func RoutePattern(r *http.Request) string {
	if ctx := chi.RouteContext(r.Context()); ctx != nil {
		return ctx.RoutePattern()
	}
	return ""
}

// Page is one page of a list.
type Page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

// EncodeCursor makes an opaque cursor from the sort key of the last item.
func EncodeCursor(parts ...string) *string {
	cursor := base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parts, "\x00")))
	return &cursor
}

// DecodeCursor reads a cursor with a text key and an ID. It returns nil without a cursor.
func DecodeCursor(cursor string) (key *string, id *uuid.UUID, err error) {
	if cursor == "" {
		return nil, nil, nil
	}
	invalid := apperr.Problems{"cursor": "The cursor is not valid."}.Err()
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, nil, invalid
	}
	text, idText, ok := strings.Cut(string(raw), "\x00")
	if !ok {
		return nil, nil, invalid
	}
	parsed, err := uuid.Parse(idText)
	if err != nil {
		return nil, nil, invalid
	}
	return &text, &parsed, nil
}

// DecodeTimeCursor is DecodeCursor for lists sorted by time.
func DecodeTimeCursor(cursor string) (*time.Time, *uuid.UUID, error) {
	key, id, err := DecodeCursor(cursor)
	if err != nil || key == nil {
		return nil, nil, err
	}
	at, err := time.Parse(time.RFC3339Nano, *key)
	if err != nil {
		return nil, nil, apperr.Problems{"cursor": "The cursor is not valid."}.Err()
	}
	return &at, id, nil
}
