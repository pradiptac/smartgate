package server_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pradiptac/smartgate/backend/internal/mobileapp"
	"github.com/pradiptac/smartgate/backend/internal/server"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

func TestOutdatedAppsAreTurnedAway(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	minimum, err := mobileapp.ParseMinimum([]string{"security_mobile/1.4.0"})
	testkit.Must(t, err)
	api := server.New(server.Dependencies{DB: e.App, Box: e.Box, Store: e.Store, Log: slog.New(slog.DiscardHandler), Now: e.Clock.Now, MinimumApps: minimum})
	for app, want := range map[string]int{
		"":                       http.StatusUnauthorized, // a browser
		"employee_mobile/0.1.0":  http.StatusUnauthorized,
		"security_mobile/1.4.0":  http.StatusUnauthorized,
		"security_mobile/1.10.0": http.StatusUnauthorized,
		"security_mobile/2.0.0":  http.StatusUnauthorized,
		"security_mobile/1.3.9":  http.StatusUpgradeRequired,
		"security_mobile/0.9.12": http.StatusUpgradeRequired,
		"security_mobile":        http.StatusUpgradeRequired,
		"security_mobile/new":    http.StatusUpgradeRequired,
	} {
		for _, call := range []string{"GET /api/v1/gate/gates", "POST /api/v1/auth/login"} {
			method, path, _ := strings.Cut(call, " ")
			r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(`{"tenant":"none","identifier":"a@example.com","password":"wrong-password-1","client_type":"security_mobile"}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set(mobileapp.Header, app)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			if w.Code != want && (want != http.StatusUnauthorized || w.Code == http.StatusUpgradeRequired) {
				t.Errorf("%s from %q: %d %s", call, app, w.Code, w.Body)
			}
		}
	}
	for _, wrong := range []string{"visitor/1.0.0", "security_mobile", "security_mobile/1.4", "security_mobile/1.4.x", "security_mobile/1.-4.0"} {
		if _, err := mobileapp.ParseMinimum([]string{wrong}); err == nil {
			t.Errorf("%q was accepted", wrong)
		}
	}
}

func TestAppFailures(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	e := testkit.New(t)
	e.Handler = server.New(server.Dependencies{DB: e.App, Box: e.Box, Store: e.Store, Log: slog.New(slog.NewJSONHandler(&log, nil)), Now: e.Clock.Now,
		MinimumApps: mobileapp.Minimum{"security_mobile": {9, 0, 0}}})
	report := func(change string, value any) map[string]any {
		body := map[string]any{
			"app": "security_mobile", "version": "1.4.0", "os": "android", "os_version": "36", "error": "TypeError", "fatal": true,
			"frames": []string{"openVisit@1:18922", "@1:7", "Object.<anonymous>@1:9"},
		}
		if change != "" {
			body[change] = value
		}
		return body
	}
	outdated := func(r *http.Request) { r.Header.Set(mobileapp.Header, "security_mobile/1.4.0") }
	e.Do(t, http.MethodPost, "/app-failures", report("", nil), outdated).Want(204, "")
	if !strings.Contains(log.String(), "openVisit@1:18922") {
		t.Errorf("the log has only %s", &log)
	}
	log.Reset()
	for field, value := range map[string]any{
		"app": "visitor", "version": "new", "os": "Meera's phone", "os_version": "Meera's", "error": "Meera Nair is not a function",
		"frames": []string{"Meera Nair 98400 12345"},
	} {
		e.Do(t, http.MethodPost, "/app-failures", report(field, value)).Want(422, "INVALID_REQUEST")
	}
	e.Do(t, http.MethodPost, "/app-failures", report("message", "Meera Nair")).Want(400, "MALFORMED_REQUEST")
	for range 22 {
		e.Do(t, http.MethodPost, "/app-failures", report("", nil)).Want(204, "")
	}
	e.Do(t, http.MethodPost, "/app-failures", report("", nil)).Want(429, "RATE_LIMITED")
	if strings.Contains(log.String(), "Meera") {
		t.Errorf("the log names somebody: %s", &log)
	}
}
