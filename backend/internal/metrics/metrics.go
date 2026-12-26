// Package metrics counts and times what the programs do, for monitoring. The numbers are
// served in the format of Prometheus, which OpenTelemetry collectors read too. No label
// names a tenant, a person or anything else that a client can choose.
package metrics

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry holds every measurement of this process.
var Registry = func() *prometheus.Registry {
	r := prometheus.NewRegistry()
	r.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}), collectors.NewBuildInfoCollector())
	return r
}()

var (
	register = promauto.With(Registry)

	// The buckets are close together around the targets in docs/testing/performance.md.
	seconds = []float64{.005, .01, .025, .05, .1, .2, .3, .5, 1, 2.5, 5, 10, 20}

	requests = register.NewHistogramVec(prometheus.HistogramOpts{
		Name: "gatepass_http_request_duration_seconds", Help: "How long requests took, by route and status.", Buckets: seconds,
	}, []string{"method", "route", "status"})
	scans = register.NewCounterVec(prometheus.CounterOpts{
		Name: "gatepass_gate_decisions_total", Help: "Answers at gates, by step (scan, entry, exit, exception) and reason code.",
	}, []string{"step", "code"})
	limited = register.NewCounterVec(prometheus.CounterOpts{
		Name: "gatepass_rate_limited_total", Help: "Requests refused because there were too many, by rule.",
	}, []string{"rule"})
	fallbacks = register.NewCounter(prometheus.CounterOpts{
		Name: "gatepass_rate_limiter_failures_total", Help: "Times that Redis did not answer the rate limiter.",
	})
	files = register.NewCounterVec(prometheus.CounterOpts{
		Name: "gatepass_storage_operations_total", Help: "Operations on the file storage, by kind and result (ok, error).",
	}, []string{"operation", "result"})
	malware = register.NewCounterVec(prometheus.CounterOpts{
		Name: "gatepass_malware_scans_total", Help: "Files checked for malware, by result (clean, infected, error).",
	}, []string{"result"})
	events = register.NewHistogramVec(prometheus.HistogramOpts{
		Name: "gatepass_outbox_event_duration_seconds", Help: "How long background work took, by type and result (delivered, retried, dead, expired).", Buckets: seconds,
	}, []string{"event_type", "result"})
	messages = register.NewCounterVec(prometheus.CounterOpts{
		Name: "gatepass_messages_total", Help: "Attempts to send a message, by channel, provider and result (sent, failed).",
	}, []string{"channel", "provider", "result"})
	appFailures = register.NewCounterVec(prometheus.CounterOpts{
		Name: "gatepass_app_failures_total", Help: "Failures that the mobile apps reported, by app and whether the app closed.",
	}, []string{"app", "fatal"})
)

var methods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions}

// Request records an answered request. The route is a pattern, never a path.
func Request(method, route string, status int, took time.Duration) {
	if !slices.Contains(methods, method) {
		method = "other"
	}
	if route == "" {
		route = "none"
	}
	requests.WithLabelValues(method, route, strconv.Itoa(status)).Observe(took.Seconds())
}

// GateDecision records what a gate answered.
func GateDecision(step, code string) { scans.WithLabelValues(step, code).Inc() }

// RateLimited records a refusal by a rule.
func RateLimited(rule string) { limited.WithLabelValues(rule).Inc() }

// RateLimiterFailed records that the shared count was out of reach.
func RateLimiterFailed() { fallbacks.Inc() }

// Storage records an operation on the file storage.
func Storage(operation string, err error) {
	result := "ok"
	if err != nil {
		result = "error"
	}
	files.WithLabelValues(operation, result).Inc()
}

// MalwareScan records a check of a file.
func MalwareScan(found string, err error) {
	result := "clean"
	if err != nil {
		result = "error"
	} else if found != "" {
		result = "infected"
	}
	malware.WithLabelValues(result).Inc()
}

// OutboxEvent records a piece of background work.
func OutboxEvent(eventType, result string, took time.Duration) {
	events.WithLabelValues(eventType, result).Observe(took.Seconds())
}

// AppFailure records a failure that a mobile app reported.
func AppFailure(app string, fatal bool) {
	appFailures.WithLabelValues(app, strconv.FormatBool(fatal)).Inc()
}

// Message records an attempt to send a message.
func Message(channel, provider string, err error) {
	result := "sent"
	if err != nil {
		result = "failed"
	}
	messages.WithLabelValues(channel, provider, result).Inc()
}

// Serve answers Prometheus until the context ends. It listens apart from the API, because
// the numbers are not for the public. Without an address it does nothing.
func Serve(ctx context.Context, address string, log *slog.Logger) {
	if address == "" {
		return
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(Registry, promhttp.HandlerOpts{
		// What can be read is still worth having when the database does not answer.
		ErrorHandling: promhttp.ContinueOnError, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}))
	srv := &http.Server{Addr: address, Handler: mux, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second}
	context.AfterFunc(ctx, func() { _ = srv.Close() })
	go func() {
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Error("measurements are not served", "error", fmt.Errorf("listen: %w", err))
		}
	}()
}
