package httpx

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/metrics"
)

// RequestDetails gives the request an ID and finds the client address. A forwarded
// address is believed only when it was added by one of the trusted proxies.
func RequestDetails(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			details := audit.Request{
				ID: "req_" + strings.ReplaceAll(uuid.NewString(), "-", ""), IP: clientIP(r, trusted), UserAgent: truncate(r.UserAgent(), 300),
			}
			w.Header().Set("X-Request-Id", details.ID)
			next.ServeHTTP(w, r.WithContext(audit.WithRequest(r.Context(), details)))
		})
	}
}

func clientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	address := remote.Addr().Unmap()
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	// Walk back from the nearest hop and stop at the first one that is not ours.
	// Anything before that was written by the client and may be invented.
	for i := len(hops) - 1; i >= 0 && isTrusted(address, trusted); i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		address = hop.Unmap()
	}
	return address
}

func isTrusted(address netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

func truncate(s string, limit int) string {
	if len(s) > limit {
		s = s[:limit]
	}
	return strings.ToValidUTF8(s, "")
}

// Log writes one line per request and measures it. It leaves out the path, query and headers, which can
// hold tokens.
func Log(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(recorder, r)
		status := recorder.Status()
		if status == 0 {
			status = http.StatusOK
		}
		level := slog.LevelInfo
		if status >= 500 {
			level = slog.LevelError
		}
		took, route := time.Since(started), RoutePattern(r)
		metrics.Request(r.Method, route, status, took)
		slog.Log(r.Context(), level, "request",
			"request_id", audit.RequestFrom(r.Context()).ID, "method", r.Method, "route", route,
			"status", status, "duration_ms", took.Milliseconds())
	})
}

// Recover turns a panic into an INTERNAL error.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if value := recover(); value != nil {
				if err, ok := value.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(value)
				}
				WriteError(w, r, fmt.Errorf("panic: %v\n%s", value, debug.Stack()))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// SecurityHeaders sets headers for an API that only ever returns JSON.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
