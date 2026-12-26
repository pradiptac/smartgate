// Package mobileapp looks after the copies of the mobile apps that are out there: it turns
// away versions that must not be used any more, and collects what made an app fail.
package mobileapp

import (
	"cmp"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/metrics"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
)

// Header is where an app says what it is, for example "security_mobile/1.4.0".
const Header = "X-GatePass-App"

// Version is made of major, minor and patch.
type Version [3]int

// ParseVersion reads "1.4.0".
func ParseVersion(s string) (Version, error) {
	var v Version
	parts := strings.Split(s, ".")
	if len(parts) != len(v) {
		return v, fmt.Errorf("%q does not look like 1.4.0", s)
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 31)
		if err != nil {
			return v, fmt.Errorf("%q does not look like 1.4.0", s)
		}
		v[i] = int(n)
	}
	return v, nil
}

func (v Version) compare(other Version) int {
	return cmp.Or(cmp.Compare(v[0], other[0]), cmp.Compare(v[1], other[1]), cmp.Compare(v[2], other[2]))
}

// Minimum holds the oldest version of each app that may still be used.
type Minimum map[string]Version

var apps = map[string]bool{"employee_mobile": true, "security_mobile": true}

// ParseMinimum reads "employee_mobile/1.2.0" and "security_mobile/1.4.0".
func ParseMinimum(items []string) (Minimum, error) {
	minimum := Minimum{}
	for _, item := range items {
		app, version, _ := strings.Cut(item, "/")
		if !apps[app] {
			return nil, fmt.Errorf("%q is no app of ours", app)
		}
		v, err := ParseVersion(version)
		if err != nil {
			return nil, err
		}
		minimum[app] = v
	}
	return minimum, nil
}

var outdated = apperr.New(http.StatusUpgradeRequired, "APP_OUTDATED",
	"This version of the app is too old. Update it to go on.")

// Require turns away versions below the minimum. It is a service to people with an old app and no
// protection against attackers, who can write what they like into the header.
func (m Minimum) Require(next http.Handler) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		app, version, _ := strings.Cut(r.Header.Get(Header), "/")
		if minimum, ok := m[app]; ok {
			if v, err := ParseVersion(version); err != nil || v.compare(minimum) < 0 {
				return outdated
			}
		}
		next.ServeHTTP(w, r)
		return nil
	})
}

// Failures writes down what made an app fail. There is no message in a report, because
// messages can quote what somebody has typed or seen.
type Failures struct {
	Limiter *ratelimit.Limiter
	Log     *slog.Logger
}

// PublicRoutes serves apps, also before anybody has signed in.
func (f *Failures) PublicRoutes(r chi.Router) {
	r.Method(http.MethodPost, "/app-failures", httpx.Handler(f.report))
}

var (
	byAddress = ratelimit.Rule{Name: "app-failures", Limit: 30, Window: time.Hour}
	osNames   = map[string]bool{"ios": true, "android": true, "web": true}
	osVersion = regexp.MustCompile(`^[0-9]{1,4}(\.[0-9]{1,4}){0,3}$`)
	errorName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,59}$`)
	// A function and a place in the code, such as "openVisit@4:18922".
	frame = regexp.MustCompile(`^[A-Za-z0-9_$.<>?]{0,120}@[0-9]{1,9}:[0-9]{1,9}$`)
)

func (f *Failures) report(w http.ResponseWriter, r *http.Request) error {
	if err := f.Limiter.Check(r.Context(), byAddress, audit.RequestFrom(r.Context()).IP.String()); err != nil {
		return err
	}
	var in struct {
		App       string   `json:"app"`
		Version   string   `json:"version"`
		OS        string   `json:"os"`
		OSVersion string   `json:"os_version"`
		Error     string   `json:"error"`
		Fatal     bool     `json:"fatal"`
		Frames    []string `json:"frames"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	problems := apperr.Problems{}
	problems.Check(apps[in.App], "app", "This is no app of ours.")
	_, err := ParseVersion(in.Version)
	problems.Check(err == nil, "version", "A version looks like 1.4.0.")
	problems.Check(osNames[in.OS], "os", "Must be ios, android or web.")
	problems.Check(osVersion.MatchString(in.OSVersion), "os_version", "A version looks like 17.5.")
	problems.Check(errorName.MatchString(in.Error), "error", "Must be the name of an error.")
	problems.Check(len(in.Frames) <= 30, "frames", "At most 30.")
	for _, line := range in.Frames {
		problems.Check(frame.MatchString(line), "frames", "Must be functions and their places in the code.")
	}
	if err := problems.Err(); err != nil {
		return err
	}
	metrics.AppFailure(in.App, in.Fatal)
	f.Log.ErrorContext(r.Context(), "app failure", "app", in.App, "version", in.Version, "os", in.OS, "os_version", in.OSVersion,
		"error", in.Error, "fatal", in.Fatal, "frames", in.Frames)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
