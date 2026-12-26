package auth

import (
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

const (
	refreshCookie = "gatepass_refresh"
	deviceCookie  = "gatepass_device"
	cookiePath    = "/api/v1/auth"
	// clientHeader must accompany the cookie. A page on another site cannot add a header
	// without a CORS preflight, so this stops forged requests even if SameSite fails.
	clientHeader = "X-GatePass-Client"
)

// HTTP serves the sign-in endpoints.
type HTTP struct {
	Service       *Service
	SecureCookies bool
}

// PublicRoutes need no access token.
func (h *HTTP) PublicRoutes(r chi.Router) {
	r.Method(http.MethodPost, "/auth/login", httpx.Handler(h.login))
	r.Method(http.MethodPost, "/auth/company/start", httpx.Handler(h.startCompany))
	r.Method(http.MethodPost, "/auth/company/finish", httpx.Handler(h.finishCompany))
	r.Method(http.MethodPost, "/auth/refresh", httpx.Handler(h.refresh))
	r.Method(http.MethodPost, "/auth/password/forgot", httpx.Handler(h.forgotPassword))
	r.Method(http.MethodPost, "/auth/password/set", httpx.Handler(h.setPassword))
}

// PendingRoutes work while the second factor is still missing.
func (h *HTTP) PendingRoutes(r chi.Router) {
	r.Method(http.MethodPost, "/auth/mfa/enroll", httpx.Handler(h.enrollMFA))
	r.Method(http.MethodPost, "/auth/mfa/verify", httpx.Handler(h.verifyMFA))
	r.Method(http.MethodPost, "/auth/logout", httpx.Handler(h.logout))
}

// Routes need a complete sign-in.
func (h *HTTP) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/auth/me", httpx.Handler(h.me))
	r.Method(http.MethodGet, "/auth/sessions", httpx.Handler(h.sessions))
	r.Method(http.MethodDelete, "/auth/sessions/{id}", httpx.Handler(h.revokeSession))
	r.Method(http.MethodGet, "/admin/company-sign-in", httpx.Handler(h.getCompanySignIn))
	r.Method(http.MethodPut, "/admin/company-sign-in", httpx.Handler(h.setCompanySignIn))
	r.Method(http.MethodDelete, "/admin/company-sign-in", httpx.Handler(h.removeCompanySignIn))
}

// Require authenticates requests. With allowPending it also lets through a user who has
// yet to complete the second factor.
func (s *Service) Require(allowPending bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok {
				return apperr.Unauthenticated
			}
			principal, step, err := s.Authenticate(r.Context(), token)
			if err != nil {
				return err
			}
			if step != StepDone && !allowPending {
				return apperr.MFARequired
			}
			next.ServeHTTP(w, r.WithContext(rbac.WithPrincipal(r.Context(), principal)))
			return nil
		})
	}
}

func (h *HTTP) login(w http.ResponseWriter, r *http.Request) error {
	var in LoginRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	cookie, err := r.Cookie(deviceCookie)
	known := err == nil && in.ClientType == Web && in.DeviceToken == ""
	if known {
		in.DeviceToken = cookie.Value
	}
	session, err := h.Service.Login(r.Context(), in)
	if err != nil {
		return err
	}
	if known {
		http.SetCookie(w, DeviceCookie(cookie.Value, h.SecureCookies)) // It lasts from the last sign-in.
	}
	h.write(w, session)
	return nil
}

func (h *HTTP) refresh(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
	}
	if cookie, err := r.Cookie(refreshCookie); err == nil && in.RefreshToken == "" && r.Header.Get(clientHeader) == Web {
		in.RefreshToken = cookie.Value
	}
	session, err := h.Service.Refresh(r.Context(), in.RefreshToken)
	if err != nil {
		return err
	}
	h.write(w, session)
	return nil
}

// write sends the session. A browser gets the refresh token only as a cookie that
// scripts cannot read.
func (h *HTTP) write(w http.ResponseWriter, session *Session) {
	if session.clientType == Web && session.RefreshToken != "" {
		http.SetCookie(w, h.cookie(session.RefreshToken, session.refreshExpiresAt))
		session.RefreshToken = ""
	}
	httpx.WriteJSON(w, http.StatusOK, session)
}

func (h *HTTP) cookie(value string, expires time.Time) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure is off only for local development without TLS.
		Name: refreshCookie, Value: value, Path: cookiePath, Expires: expires,
		HttpOnly: true, Secure: h.SecureCookies, SameSite: http.SameSiteStrictMode,
	}
}

// DeviceCookie keeps the credential of a registered browser where scripts cannot read it. It
// stays when somebody signs out: it belongs to the desk and not to a person, and is of no
// use without a password.
func DeviceCookie(credential string, secure bool) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure is off only for local development without TLS.
		Name: deviceCookie, Value: credential, Path: cookiePath, MaxAge: int((400 * 24 * time.Hour).Seconds()),
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
	}
}

func (h *HTTP) forgotPassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Tenant     string `json:"tenant"`
		Identifier string `json:"identifier"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := h.Service.ForgotPassword(r.Context(), in.Tenant, in.Identifier); err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func (h *HTTP) setPassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := h.Service.SetPassword(r.Context(), in.Token, in.Password); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *HTTP) enrollMFA(w http.ResponseWriter, r *http.Request) error {
	enrollment, err := h.Service.EnrollMFA(r.Context(), rbac.FromContext(r.Context()))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, enrollment)
	return nil
}

func (h *HTTP) verifyMFA(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	session, err := h.Service.VerifyMFA(r.Context(), rbac.FromContext(r.Context()), in.Code)
	if err != nil {
		return err
	}
	h.write(w, session)
	return nil
}

func (h *HTTP) logout(w http.ResponseWriter, r *http.Request) error {
	if err := h.Service.Logout(r.Context(), rbac.FromContext(r.Context())); err != nil {
		return err
	}
	http.SetCookie(w, h.cookie("", time.Unix(0, 0)))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type tenantView struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Slug string    `json:"slug"`
}

type roleView struct {
	Key        string       `json:"key"`
	Name       string       `json:"name"`
	TenantWide bool         `json:"tenant_wide"`
	Scopes     []rbac.Scope `json:"scopes"`
}

type deviceView struct {
	ID     uuid.UUID `json:"id"`
	Status string    `json:"status"`
}

type meView struct {
	ID          uuid.UUID         `json:"id"`
	DisplayName string            `json:"display_name"`
	EmployeeID  *uuid.UUID        `json:"employee_id"`
	Tenant      tenantView        `json:"tenant"`
	Roles       []roleView        `json:"roles"`
	Permissions []rbac.Permission `json:"permissions"`
	Device      *deviceView       `json:"device"`
}

func (h *HTTP) me(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	view := meView{
		ID: p.UserID, DisplayName: p.DisplayName, EmployeeID: p.EmployeeID,
		Tenant: tenantView{ID: p.TenantID, Name: p.TenantName, Slug: p.TenantSlug},
		Roles:  []roleView{}, Permissions: p.Grants.Permissions(),
	}
	for _, grant := range p.Grants {
		view.Roles = append(view.Roles, roleView{Key: grant.RoleKey, Name: grant.RoleName, TenantWide: grant.TenantWide, Scopes: grant.Scopes})
	}
	if p.DeviceID != nil {
		view.Device = &deviceView{ID: *p.DeviceID, Status: p.DeviceStatus}
	}
	httpx.WriteJSON(w, http.StatusOK, view)
	return nil
}

type sessionView struct {
	ID         uuid.UUID   `json:"id"`
	ClientType string      `json:"client_type"`
	DeviceID   *uuid.UUID  `json:"device_id"`
	IPAddress  *netip.Addr `json:"ip_address"`
	UserAgent  *string     `json:"user_agent"`
	CreatedAt  time.Time   `json:"created_at"`
	LastSeenAt time.Time   `json:"last_seen_at"`
	ExpiresAt  time.Time   `json:"expires_at"`
	Current    bool        `json:"current"`
}

func (h *HTTP) sessions(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	rows, err := h.Service.Sessions(r.Context(), p)
	if err != nil {
		return err
	}
	page := httpx.Page[sessionView]{Items: []sessionView{}}
	for _, row := range rows {
		page.Items = append(page.Items, sessionView{
			ID: row.ID, ClientType: row.ClientType, DeviceID: row.DeviceID, IPAddress: row.IpAddress, UserAgent: row.UserAgent,
			CreatedAt: row.CreatedAt, LastSeenAt: row.LastSeenAt, ExpiresAt: row.ExpiresAt, Current: row.ID == p.SessionID,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (h *HTTP) revokeSession(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := h.Service.RevokeOwnSession(r.Context(), rbac.FromContext(r.Context()), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
