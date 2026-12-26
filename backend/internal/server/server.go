// Package server assembles the HTTP API.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/redis/go-redis/v9"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/auth"
	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/dataexport"
	"github.com/pradiptac/smartgate/backend/internal/device"
	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/emergency"
	"github.com/pradiptac/smartgate/backend/internal/employee"
	"github.com/pradiptac/smartgate/backend/internal/entitlement"
	"github.com/pradiptac/smartgate/backend/internal/gate"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/inbox"
	"github.com/pradiptac/smartgate/backend/internal/message"
	"github.com/pradiptac/smartgate/backend/internal/mobileapp"
	"github.com/pradiptac/smartgate/backend/internal/oidc"
	"github.com/pradiptac/smartgate/backend/internal/organization"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/privacy"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/report"
	"github.com/pradiptac/smartgate/backend/internal/role"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
	"github.com/pradiptac/smartgate/backend/internal/tenant"
	"github.com/pradiptac/smartgate/backend/internal/user"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

// Dependencies is what the API needs from outside.
type Dependencies struct {
	DB          *database.DB
	Redis       *redis.Client
	Box         *secrets.Box
	Tokens      *auth.Tokens
	Store       *storage.Store
	Log         *slog.Logger
	Now         func() time.Time
	PhoneRegion string
	// Companies talks to the providers of company accounts, which send people back to one of
	// these web apps.
	Companies                    *oidc.Client
	AdminWebURL, ReceptionWebURL string
	// VisitorWebURL is where the code of a pass leads.
	VisitorWebURL  string
	SecureCookies  bool
	TrustedProxies []netip.Prefix
	AllowedOrigins []string
	// MinimumApps are the oldest versions of the mobile apps that may be used.
	MinimumApps mobileapp.Minimum
}

// New returns the API's router.
func New(d Dependencies) *chi.Mux {
	limiter := ratelimit.New(d.Redis, d.Log)
	authService := &auth.Service{
		DB: d.DB, Box: d.Box, Tokens: d.Tokens, Limiter: limiter, Region: d.PhoneRegion, Now: d.Now,
		Companies: d.Companies, WebApps: map[string]string{auth.AdminWeb: d.AdminWebURL, auth.ReceptionWeb: d.ReceptionWebURL},
	}
	authHTTP := &auth.HTTP{Service: authService, SecureCookies: d.SecureCookies}
	contacts := &contact.Service{DB: d.DB, Box: d.Box, Limiter: limiter, Region: d.PhoneRegion, Now: d.Now}
	tenants := &tenant.Service{DB: d.DB, Limiter: limiter, Now: d.Now}
	units := &organization.Service{DB: d.DB, Tenants: tenants, Now: d.Now}
	employees := &employee.Service{DB: d.DB, Box: d.Box, Limiter: limiter, Tenants: tenants, Region: d.PhoneRegion, Now: d.Now}

	passes := &pass.Service{DB: d.DB, Box: d.Box, Limiter: limiter, Store: d.Store, VisitorWebURL: d.VisitorWebURL, Now: d.Now}
	visitors := &visitor.Service{DB: d.DB, Box: d.Box, Store: d.Store, Contacts: contacts, Passes: passes, Region: d.PhoneRegion, Now: d.Now}
	documents := &document.Service{DB: d.DB, Box: d.Box, Store: d.Store, Limiter: limiter, Tenants: tenants, Contacts: contacts, Now: d.Now}

	bookings := &booking.Service{
		DB: d.DB, Box: d.Box, Limiter: limiter, Tenants: tenants, Contacts: contacts, Visitors: visitors, Documents: documents, Passes: passes, Now: d.Now,
	}

	r := chi.NewRouter()
	r.Use(httpx.RequestDetails(d.TrustedProxies), httpx.Log, httpx.Recover, httpx.SecurityHeaders, middleware.Timeout(20*time.Second))
	if len(d.AllowedOrigins) > 0 {
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins: d.AllowedOrigins, AllowCredentials: true, MaxAge: 600,
			AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
			AllowedHeaders: []string{"Authorization", "Content-Type", "Idempotency-Key", "X-GatePass-Client", mobileapp.Header},
			ExposedHeaders: []string{"X-Request-Id"},
		}))
	}
	r.NotFound(httpx.Handler(func(http.ResponseWriter, *http.Request) error { return apperr.NotFound }).ServeHTTP)
	r.MethodNotAllowed(httpx.Handler(func(http.ResponseWriter, *http.Request) error {
		return apperr.New(http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "This address does not support that method.")
	}).ServeHTTP)

	// healthz says that the process runs; readyz that it can serve.
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r.Method(http.MethodGet, "/readyz", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		// Redis is not checked: the API works without it.
		if err := d.DB.Ping(ctx); err != nil {
			d.Log.ErrorContext(ctx, "database is not reachable", "error", err)
			return apperr.New(http.StatusServiceUnavailable, "NOT_READY", "The service is starting or cannot reach its database.")
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))

	r.Route("/api/v1", func(r chi.Router) {
		// Outdated apps can still say why they fail.
		(&mobileapp.Failures{Limiter: limiter, Log: d.Log}).PublicRoutes(r)
		r = r.With(d.MinimumApps.Require)
		r.Group(func(r chi.Router) {
			authHTTP.PublicRoutes(r)
			contacts.PublicRoutes(r)
			tenants.PublicRoutes(r)
			units.PublicRoutes(r)
			employees.PublicRoutes(r)
			documents.PublicRoutes(r)
			bookings.PublicRoutes(r)
			passes.PublicRoutes(r)
		})
		r.Group(func(r chi.Router) {
			r.Use(authService.Require(true))
			authHTTP.PendingRoutes(r)
		})
		r.Group(func(r chi.Router) {
			r.Use(authService.Require(false))
			authHTTP.Routes(r)
			tenants.Routes(r)
			units.Routes(r)
			employees.Routes(r)
			visitors.Routes(r)
			(&privacy.Service{DB: d.DB, Box: d.Box, Visitors: visitors, Now: d.Now}).Routes(r)
			documents.Routes(r)
			bookings.Routes(r)
			passes.Routes(r)
			(&gate.Service{DB: d.DB, Limiter: limiter, Store: d.Store, Passes: passes, Now: d.Now}).Routes(r)
			(&emergency.Service{DB: d.DB, Limiter: limiter, Now: d.Now}).Routes(r)
			(&message.Service{DB: d.DB, Now: d.Now}).Routes(r)
			(&report.Service{DB: d.DB, Limiter: limiter, Now: d.Now}).Routes(r)
			(&entitlement.Service{DB: d.DB, Now: d.Now}).Routes(r)
			(&dataexport.Service{DB: d.DB, Box: d.Box, Store: d.Store, Limiter: limiter, Now: d.Now}).Routes(r)
			(&inbox.Service{DB: d.DB}).Routes(r)
			(&role.Service{DB: d.DB, Now: d.Now}).Routes(r)
			(&user.Service{DB: d.DB, Now: d.Now}).Routes(r)
			(&device.Service{DB: d.DB, SecureCookies: d.SecureCookies, Now: d.Now}).Routes(r)
		})
	})
	return r
}
