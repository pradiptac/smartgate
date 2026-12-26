package server_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/pradiptac/smartgate/backend/internal/oidc"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

const (
	directoryID  = "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed"
	clientID     = "gatepass-client"
	clientSecret = "s3cret-of-the-client"
)

func microsoft(secret string) object {
	return object{"provider": "microsoft", "directory": directoryID, "client_id": clientID, "client_secret": secret}
}

// provider stands in for Microsoft and Google. It checks what it gets as they do.
type provider struct {
	*httptest.Server
	t   *testing.T
	e   *testkit.Env
	key *rsa.PrivateKey
	// sign is the key that signs, if it is not the one that is published.
	sign *rsa.PrivateKey
	// claims changes what the ID token says.
	claims func(jwt.MapClaims)
	// down makes the provider fail.
	down bool
	// started holds what the browser brought, for the next code.
	started url.Values
	kid     string
}

func newProvider(t *testing.T, e *testkit.Env) *provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	testkit.Must(t, err)
	p := &provider{t: t, e: e, key: key, sign: key, kid: "one"}
	p.Server = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.Close)
	e.Companies.MicrosoftAddress = p.URL
	e.Companies.Google = &oidc.Endpoints{
		Issuers: []string{"https://accounts.google.com"}, Authorize: p.URL + "/google/authorize", Token: p.URL + "/google/token", Keys: p.URL + "/google/keys",
	}
	return p
}

func (p *provider) serve(w http.ResponseWriter, r *http.Request) {
	reply := func(status int, body any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	switch {
	case p.down:
		http.Error(w, "<html>out of order</html>", http.StatusServiceUnavailable)
	case strings.HasSuffix(r.URL.Path, "/keys"):
		reply(200, object{"keys": []object{{
			"kty": "RSA", "use": "sig", "kid": p.kid, "n": base64.RawURLEncoding.EncodeToString(p.key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(p.key.E)).Bytes()),
		}}})
	case strings.HasSuffix(r.URL.Path, "/token"):
		testkit.Must(p.t, r.ParseForm())
		challenge := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		switch {
		case r.PostForm.Get("client_id") != clientID || r.PostForm.Get("client_secret") != clientSecret:
			reply(401, object{"error": "invalid_client"})
		case r.PostForm.Get("code") != "good" || r.PostForm.Get("grant_type") != "authorization_code" ||
			r.PostForm.Get("redirect_uri") != p.started.Get("redirect_uri") ||
			base64.RawURLEncoding.EncodeToString(challenge[:]) != p.started.Get("code_challenge"):
			reply(400, object{"error": "invalid_grant"})
		default:
			reply(200, object{"id_token": p.token(strings.HasPrefix(r.URL.Path, "/google"))})
		}
	default:
		p.t.Errorf("unexpected call to %s", r.URL)
	}
}

func (p *provider) token(google bool) string {
	now := p.e.Clock.Now()
	claims := jwt.MapClaims{"aud": clientID, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "nonce": p.started.Get("nonce")}
	if google {
		claims["iss"], claims["sub"], claims["hd"] = "https://accounts.google.com", "g-1", "acme.example"
		claims["email"], claims["email_verified"] = "asha@acme.example", true
	} else {
		claims["iss"], claims["tid"] = p.URL+"/"+directoryID+"/v2.0", directoryID
		claims["oid"], claims["sub"], claims["preferred_username"] = "object-1", "pairwise-1", "Asha@acme.example"
	}
	if p.claims != nil {
		p.claims(claims)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = p.kid
	text, err := token.SignedString(p.sign)
	testkit.Must(p.t, err)
	return text
}

func fromWeb(r *http.Request) { r.Header.Set("X-GatePass-Client", "web") }

// start begins a sign-in at the desk and returns the cookie of the attempt.
func (p *provider) start(t *testing.T, tenant string) *http.Cookie {
	t.Helper()
	var began struct{ URL string }
	response := p.e.Do(t, http.MethodPost, "/auth/company/start", object{"tenant": tenant, "app": "reception"}).Want(200, "")
	response.Decode(&began)
	address, err := url.Parse(began.URL)
	testkit.Must(t, err)
	p.started = address.Query()
	if len(response.Cookies) != 1 {
		t.Fatalf("%d cookies", len(response.Cookies))
	}
	return response.Cookies[0]
}

func (p *provider) finish(t *testing.T, cookie *http.Cookie, code string, options ...testkit.Option) *testkit.Response {
	t.Helper()
	options = append(options, fromWeb, func(r *http.Request) { r.AddCookie(cookie) })
	return p.e.Do(t, http.MethodPost, "/auth/company/finish", object{"state": p.started.Get("state"), "code": code}, options...)
}

func (p *provider) signIn(t *testing.T, tenant string) *testkit.Response {
	t.Helper()
	return p.finish(t, p.start(t, tenant), "good")
}

// connected is an organization that signs in with Microsoft accounts.
func connected(t *testing.T) (*testkit.Env, *testkit.Tenant, testkit.Option, *provider) {
	t.Helper()
	e := testkit.New(t)
	p := newProvider(t, e)
	acme := e.NewTenant(t, "acme")
	admin := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	e.Do(t, http.MethodPut, "/admin/company-sign-in", microsoft(clientSecret), admin).Want(204, "")
	return e, acme, admin, p
}

func count(t *testing.T, e *testkit.Env, sql string, args ...any) (n int) {
	t.Helper()
	testkit.Must(t, e.Owner.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

func TestSignInWithCompanyAccount(t *testing.T) {
	t.Parallel()
	e, acme, admin, p := connected(t)
	asha := acme.NewUser(t, "asha", rbac.RoleEmployee)

	cookie := p.start(t, "acme")
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/api/v1/auth" || cookie.MaxAge != 600 {
		t.Errorf("weak cookie: %s", cookie)
	}
	for name, want := range map[string]string{
		"response_type": "code", "client_id": clientID, "code_challenge_method": "S256", "redirect_uri": "https://reception.example/company-sign-in",
	} {
		expect(t, name, p.started.Get(name), want)
	}
	response := p.finish(t, cookie, "good").Want(200, "")
	var session testkit.Session
	response.Decode(&session)
	if session.Next != "none" || session.RefreshToken != "" || len(response.Cookies) != 2 || response.Cookies[0].MaxAge >= 0 {
		t.Fatalf("session %+v, cookies %v", session, response.Cookies)
	}
	me(t, e, testkit.Bearer(session.AccessToken)).Want(200, "")
	var account struct {
		HasCompanyAccount bool `json:"has_company_account"`
	}
	e.Do(t, http.MethodGet, "/admin/users/"+asha.ID.String(), nil, admin).Want(200, "").Decode(&account)
	if !account.HasCompanyAccount {
		t.Error("the administrator does not see the company account")
	}

	// From now on the account counts and not the address, which may change.
	p.claims = func(c jwt.MapClaims) { c["preferred_username"] = "asha.rao@acme.example" }
	p.signIn(t, "acme").Want(200, "")
	// Whoever gets the address later is somebody else.
	p.claims = func(c jwt.MapClaims) { c["oid"] = "object-2" }
	p.signIn(t, "acme").Want(403, "NO_ACCOUNT")
	// Unless an administrator says that it is the same person.
	e.Do(t, http.MethodPost, "/admin/users/"+asha.ID.String()+"/company-account/forget", nil, admin).Want(204, "")
	me(t, e, testkit.Bearer(session.AccessToken)).Want(401, "UNAUTHENTICATED")
	e.Do(t, http.MethodPost, "/admin/users/"+asha.ID.String()+"/company-account/forget", nil, admin).Want(409, "INVALID_STATE")
	p.signIn(t, "acme").Want(200, "")
	p.claims = nil
	p.signIn(t, "acme").Want(403, "NO_ACCOUNT")
	expectCount(t, "links recorded", count(t, e, "SELECT count(*) FROM audit_logs WHERE action = 'user.company_account_linked'"), 2)
	expectCount(t, "refusals recorded", count(t, e, "SELECT count(*) FROM audit_logs WHERE action = 'auth.login_failed' AND after_data->>'reason' = 'other_account'"), 2)
	// The password works as before.
	asha.Login(t)
}

func TestNewWorkEmailNeedsItsOwnCompanyAccount(t *testing.T) {
	t.Parallel()
	e, acme, admin, p := connected(t)
	asha := acme.NewUser(t, "asha", rbac.RoleEmployee)
	p.signIn(t, "acme").Want(200, "")
	e.Do(t, http.MethodPut, "/admin/employees/"+asha.EmployeeID.String(), object{
		"company_id": acme.CompanyID, "full_name": "asha", "work_email": "rao@acme.example", "accepts_visitors": true,
	}, admin).Want(204, "")
	p.signIn(t, "acme").Want(403, "NO_ACCOUNT")
	p.claims = func(c jwt.MapClaims) { c["preferred_username"] = "rao@acme.example" }
	p.signIn(t, "acme").Want(200, "")
}

func TestCompanyAccountDoesNotReplaceSecondFactor(t *testing.T) {
	t.Parallel()
	e, acme, _, p := connected(t)
	acme.NewUser(t, "chief", rbac.RoleTenantAdmin)
	p.claims = func(c jwt.MapClaims) { c["preferred_username"] = "chief@acme.example" }
	var session testkit.Session
	response := p.signIn(t, "acme").Want(200, "")
	response.Decode(&session)
	if session.Next != "mfa_enroll" || len(response.Cookies) != 1 {
		t.Fatalf("next %q, %d cookies", session.Next, len(response.Cookies))
	}
	me(t, e, testkit.Bearer(session.AccessToken)).Want(403, "MFA_REQUIRED")
	testkit.EnrollAndVerify(t, e, session.AccessToken).Want(200, "")
	p.signIn(t, "acme").Want(200, "").Decode(&session)
	expect(t, "next", session.Next, "mfa_verify")
}

func TestInvitedPersonJoinsWithCompanyAccount(t *testing.T) {
	t.Parallel()
	e, acme, admin, p := connected(t)
	var created struct{ ID string }
	e.Do(t, http.MethodPost, "/admin/employees", object{
		"company_id": acme.CompanyID, "full_name": "Asha", "work_email": "asha@acme.example", "accepts_visitors": true,
	}, admin).Want(201, "").Decode(&created)
	// An employee is not yet somebody who may sign in.
	p.signIn(t, "acme").Want(403, "NO_ACCOUNT")
	e.Do(t, http.MethodPost, "/admin/employees/"+created.ID+"/invite", nil, admin).Want(204, "")
	p.signIn(t, "acme").Want(200, "")
	expectCount(t, "active", count(t, e, "SELECT count(*) FROM users WHERE display_name = 'Asha' AND status = 'active' AND password_hash IS NULL"), 1)
}

func TestCompanyAccountsThatMayNotComeIn(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		sql    string
		claims func(jwt.MapClaims)
	}{
		"unknown":          {"", func(c jwt.MapClaims) { c["preferred_username"] = "nobody@acme.example" }},
		"no address":       {"", func(c jwt.MapClaims) { delete(c, "preferred_username") }},
		"guest":            {"", func(c jwt.MapClaims) { c["idp"] = "https://sts.windows.net/other/" }},
		"other directory":  {"", func(c jwt.MapClaims) { c["tid"] = "9b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed" }},
		"suspended":        {"UPDATE users SET status = 'suspended' WHERE display_name = 'asha'", nil},
		"employee left":    {"UPDATE employees SET status = 'inactive' WHERE full_name = 'asha'", nil},
		"locked":           {"UPDATE users SET locked_until = now() + interval '1 hour' WHERE display_name = 'asha'", nil},
		"not her address":  {"UPDATE user_identities SET verified_at = NULL WHERE value = 'asha@acme.example'", nil},
		"only a mobile no": {"UPDATE user_identities SET identity_type = 'mobile', value = '+919876543210' WHERE value = 'asha@acme.example'", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e, acme, _, p := connected(t)
			acme.NewUser(t, "asha", rbac.RoleEmployee)
			if c.sql != "" {
				_, err := e.Owner.Exec(context.Background(), c.sql)
				testkit.Must(t, err)
			}
			p.claims = c.claims
			p.signIn(t, "acme").Want(403, "NO_ACCOUNT")
			expectCount(t, "refusals", count(t, e, "SELECT count(*) FROM audit_logs WHERE action = 'auth.login_failed'"), 1)
			expectCount(t, "links", count(t, e, "SELECT count(*) FROM user_identities WHERE identity_type = 'oidc'"), 0)
		})
	}
}

func TestForgedProofIsRefused(t *testing.T) {
	t.Parallel()
	stranger, err := rsa.GenerateKey(rand.Reader, 2048)
	testkit.Must(t, err)
	e, acme, _, p := connected(t)
	acme.NewUser(t, "asha", rbac.RoleEmployee)
	for name, change := range map[string]func(){
		"signature":       func() { p.sign = stranger },
		"another app":     func() { p.claims = func(c jwt.MapClaims) { c["aud"] = "another-app" } },
		"another issuer":  func() { p.claims = func(c jwt.MapClaims) { c["iss"] = "https://evil.example" } },
		"another sign-in": func() { p.claims = func(c jwt.MapClaims) { c["nonce"] = "old" } },
		"no nonce":        func() { p.claims = func(c jwt.MapClaims) { delete(c, "nonce") } },
		"old":             func() { p.claims = func(c jwt.MapClaims) { c["exp"] = e.Clock.Now().Add(-2 * time.Minute).Unix() } },
		"no end":          func() { p.claims = func(c jwt.MapClaims) { delete(c, "exp") } },
		"nobody":          func() { p.claims = func(c jwt.MapClaims) { delete(c, "oid") } },
	} {
		p.sign, p.claims = p.key, nil
		change()
		t.Log(name)
		p.signIn(t, "acme").Want(422, "COMPANY_SIGN_IN_FAILED")
	}
	p.sign, p.claims = p.key, nil
	p.signIn(t, "acme").Want(200, "")

	// A new key of the provider is found, though not more than once a minute.
	p.key, p.sign, p.kid = stranger, stranger, "two"
	p.signIn(t, "acme").Want(422, "COMPANY_SIGN_IN_FAILED")
	e.Clock.Advance(2 * time.Minute)
	p.signIn(t, "acme").Want(200, "")
}

func TestOnlyTheBrowserThatBeganCanFinish(t *testing.T) {
	t.Parallel()
	e, acme, _, p := connected(t)
	acme.NewUser(t, "asha", rbac.RoleEmployee)
	refused := func(r *testkit.Response) { t.Helper(); r.Want(422, "COMPANY_SIGN_IN_FAILED") }

	body := object{"state": "x", "code": "good"}
	refused(e.Do(t, http.MethodPost, "/auth/company/finish", body, fromWeb))
	old := p.start(t, "acme")
	refused(e.Do(t, http.MethodPost, "/auth/company/finish", body, fromWeb, func(r *http.Request) { r.AddCookie(old) }))
	body["state"] = p.started.Get("state")
	refused(e.Do(t, http.MethodPost, "/auth/company/finish", body, func(r *http.Request) { r.AddCookie(old) })) // Without the header.
	forged := *old
	forged.Value = old.Value[:len(old.Value)-4] + "AAAA"
	refused(p.finish(t, &forged, "good"))
	refused(p.finish(t, old, "bad"))
	refused(p.finish(t, old, ""))
	p.start(t, "acme")
	refused(p.finish(t, old, "good")) // The attempt of another tab.
	late := p.start(t, "acme")
	e.Clock.Advance(11 * time.Minute)
	refused(p.finish(t, late, "good"))
}

func TestProviderThatDoesNotWork(t *testing.T) {
	t.Parallel()
	e, acme, admin, p := connected(t)
	acme.NewUser(t, "asha", rbac.RoleEmployee)
	p.down = true
	p.signIn(t, "acme").Want(503, "COMPANY_SIGN_IN_UNAVAILABLE")
	p.down = false
	e.Do(t, http.MethodPut, "/admin/company-sign-in", microsoft("expired-secret"), admin).Want(204, "")
	p.signIn(t, "acme").Want(502, "COMPANY_SIGN_IN_SETUP")
	begin := object{"tenant": "acme", "app": "reception"}
	e.Do(t, http.MethodDelete, "/admin/company-sign-in", nil, admin).Want(204, "")
	e.Do(t, http.MethodDelete, "/admin/company-sign-in", nil, admin).Want(404, "NOT_FOUND")
	e.Do(t, http.MethodPost, "/auth/company/start", begin).Want(404, "NO_COMPANY_SIGN_IN")
	begin["tenant"] = "nowhere"
	e.Do(t, http.MethodPost, "/auth/company/start", begin).Want(404, "NO_COMPANY_SIGN_IN")
	e.Do(t, http.MethodPost, "/auth/company/start", object{"tenant": "", "app": "https://evil.example"}).Want(422, "INVALID_REQUEST")
}

func TestGoogleWorkspace(t *testing.T) {
	t.Parallel()
	e, acme, admin, p := connected(t)
	acme.NewUser(t, "asha", rbac.RoleEmployee)
	google := object{"provider": "google", "directory": "Acme.example ", "client_id": clientID, "client_secret": clientSecret}
	e.Do(t, http.MethodPut, "/admin/company-sign-in", google, admin).Want(204, "")
	for _, change := range []func(jwt.MapClaims){
		func(c jwt.MapClaims) { delete(c, "hd") }, // A private account with a work address.
		func(c jwt.MapClaims) { c["hd"] = "other.example" },
		func(c jwt.MapClaims) { c["email_verified"] = false },
	} {
		p.claims = change
		p.signIn(t, "acme").Want(403, "NO_ACCOUNT")
	}
	p.claims = nil
	p.signIn(t, "acme").Want(200, "")
	expect(t, "domain", p.started.Get("hd"), "acme.example")
}

func TestOneOrganizationCannotSignInToAnother(t *testing.T) {
	t.Parallel()
	e, acme, _, p := connected(t)
	acme.NewUser(t, "asha", rbac.RoleEmployee)
	p.signIn(t, "acme").Want(200, "")
	// The other organization connects the same directory, but asha has no account there.
	other := e.NewTenant(t, "other")
	boss := other.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	e.Do(t, http.MethodPost, "/auth/company/start", object{"tenant": "other", "app": "admin"}).Want(404, "NO_COMPANY_SIGN_IN")
	e.Do(t, http.MethodPut, "/admin/company-sign-in", microsoft(clientSecret), boss).Want(204, "")
	p.signIn(t, "other").Want(403, "NO_ACCOUNT")
}

func TestCompanySignInSettings(t *testing.T) {
	t.Parallel()
	e, acme, admin, _ := connected(t)
	get := func() (s struct {
		Current *struct {
			Directory string
			ClientID  string `json:"client_id"`
		}
		ReturnURLs []string `json:"return_urls"`
	}) {
		response := e.Do(t, http.MethodGet, "/admin/company-sign-in", nil, admin).Want(200, "")
		if strings.Contains(string(response.Body), clientSecret) {
			t.Error("shows the secret")
		}
		response.Decode(&s)
		return s
	}
	expect(t, "directory", get().Current.Directory, directoryID)
	expect(t, "return address", get().ReturnURLs[0], "https://admin.example/company-sign-in")
	put := func(changes object) *testkit.Response {
		body := microsoft("")
		for k, v := range changes {
			body[k] = v
		}
		return e.Do(t, http.MethodPut, "/admin/company-sign-in", body, admin)
	}
	put(nil).Want(204, "")
	// The secret of one registration is not sent to another.
	put(object{"client_id": "another"}).Want(422, "INVALID_REQUEST")
	put(object{"directory": "9b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed"}).Want(422, "INVALID_REQUEST")
	for _, bad := range []object{
		{"provider": "facebook"}, {"directory": "common"}, {"directory": "../evil"}, {"client_id": " "},
		{"provider": "google", "directory": "https://acme.example"}, {"provider": "google", "directory": "acme"},
	} {
		bad["client_secret"] = clientSecret
		put(bad).Want(422, "INVALID_REQUEST")
	}
	expectCount(t, "secrets in the log", count(t, e, "SELECT count(*) FROM audit_logs WHERE after_data::text LIKE '%' || $1 || '%'", clientSecret), 0)
	expectCount(t, "changes in the log", count(t, e, "SELECT count(*) FROM audit_logs WHERE action = 'settings.company_sign_in_updated'"), 2)

	// Rules for visitors are one thing. Who decides who gets in is another.
	clerk := acme.NewUser(t, "clerk", "")
	acme.Assign(t, clerk, acme.NewRole(t, "clerk", rbac.SettingsManage, rbac.TenantUpdate, rbac.UserManage))
	e.Do(t, http.MethodPut, "/admin/company-sign-in", microsoft(clientSecret), clerk.SignIn(t)).Want(403, "FORBIDDEN")
}

func TestSignInAtRegisteredDeskWithCompanyAccount(t *testing.T) {
	t.Parallel()
	e, acme, _, p := connected(t)
	acme.NewUser(t, "asha", rbac.RoleReception)
	token, hash := secrets.NewToken()
	_, err := e.Owner.Exec(context.Background(), `INSERT INTO registered_devices (tenant_id, location_id, name, platform, credential_hash, registered_by)
		SELECT $1, $2, 'Desk', 'web', $3, id FROM users WHERE display_name = 'asha'`, acme.TenantID, acme.LocationID, hash)
	testkit.Must(t, err)
	var session testkit.Session
	p.finish(t, p.start(t, "acme"), "good", func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: "gatepass_device", Value: token})
	}).Want(200, "").Decode(&session)
	var view struct{ Device *struct{ Status string } }
	me(t, e, testkit.Bearer(session.AccessToken)).Want(200, "").Decode(&view)
	if view.Device == nil {
		t.Error("the desk is not known")
	}
}
