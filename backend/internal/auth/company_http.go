package auth

import (
	"encoding/base64"
	"net/http"

	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

const attemptCookie = "gatepass_company"

func (h *HTTP) startCompany(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Tenant string `json:"tenant"`
		App    string `json:"app"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	address, sealed, err := h.Service.StartCompany(r.Context(), in.Tenant, in.App)
	if err != nil {
		return err
	}
	http.SetCookie(w, h.attemptCookie(base64.RawURLEncoding.EncodeToString(sealed), int(attemptLifetime.Seconds())))
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"url": address})
	return nil
}

func (h *HTTP) attemptCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure is off only for local development without TLS.
		Name: attemptCookie, Value: value, Path: cookiePath, MaxAge: maxAge,
		HttpOnly: true, Secure: h.SecureCookies, SameSite: http.SameSiteStrictMode,
	}
}

func (h *HTTP) finishCompany(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		State string `json:"state"`
		Code  string `json:"code"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	cookie, err := r.Cookie(attemptCookie)
	if err != nil || r.Header.Get(clientHeader) != Web {
		return errCompanyAttempt
	}
	http.SetCookie(w, h.attemptCookie("", -1)) // Good for one try.
	sealed, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return errCompanyAttempt
	}
	device, err := r.Cookie(deviceCookie)
	known, token := err == nil, ""
	if known {
		token = device.Value
	}
	session, err := h.Service.FinishCompany(r.Context(), sealed, in.State, in.Code, token)
	if err != nil {
		return err
	}
	if known {
		http.SetCookie(w, DeviceCookie(token, h.SecureCookies))
	}
	h.write(w, session)
	return nil
}

func requireSignInManage(r *http.Request) (*rbac.Principal, error) {
	p := rbac.FromContext(r.Context())
	return p, p.Require(rbac.SignInManage, rbac.Resource{})
}

func (h *HTTP) getCompanySignIn(w http.ResponseWriter, r *http.Request) error {
	p, err := requireSignInManage(r)
	if err != nil {
		return err
	}
	current, err := h.Service.companySignIn(r.Context(), p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Current *CompanySignIn `json:"current"`
		// ReturnURLs have to be registered with the provider.
		ReturnURLs []string `json:"return_urls"`
	}{current, []string{h.Service.WebApps[AdminWeb] + returnPath, h.Service.WebApps[ReceptionWeb] + returnPath}})
	return nil
}

func (h *HTTP) setCompanySignIn(w http.ResponseWriter, r *http.Request) error {
	p, err := requireSignInManage(r)
	if err != nil {
		return err
	}
	var in CompanySignInChange
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := h.Service.SetCompanySignIn(r.Context(), p, in); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *HTTP) removeCompanySignIn(w http.ResponseWriter, r *http.Request) error {
	p, err := requireSignInManage(r)
	if err != nil {
		return err
	}
	if err := h.Service.RemoveCompanySignIn(r.Context(), p); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
