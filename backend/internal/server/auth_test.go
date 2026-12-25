package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pradiptac/smartgate/backend/internal/auth"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

func loginBody(tenant, identifier, password string) map[string]string {
	return map[string]string{"tenant": tenant, "identifier": identifier, "password": password, "client_type": "employee_mobile"}
}

func refresh(t *testing.T, e *testkit.Env, token string) *testkit.Response {
	t.Helper()
	return e.Do(t, http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": token})
}

func me(t *testing.T, e *testkit.Env, as testkit.Option) *testkit.Response {
	t.Helper()
	return e.Do(t, http.MethodGet, "/auth/me", nil, as)
}

func TestLogin(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	asha := acme.NewUser(t, "asha", rbac.RoleEmployee)

	session := asha.Login(t)
	var profile struct {
		DisplayName string `json:"display_name"`
		Tenant      struct{ Slug string }
		Permissions []string
	}
	me(t, e, testkit.Bearer(session.AccessToken)).Want(200, "").Decode(&profile)
	if profile.DisplayName != "asha" || profile.Tenant.Slug != "acme" || len(profile.Permissions) != 4 {
		t.Errorf("unexpected profile: %+v", profile)
	}

	// Each failure must look the same, or it reveals which accounts exist.
	var bodies []string
	for _, body := range []map[string]string{
		loginBody("acme", asha.Email, "wrong password"),
		loginBody("acme", "nobody@acme.example", testkit.Password),
		loginBody("nowhere", asha.Email, testkit.Password),
		loginBody("acme", "not an identifier", testkit.Password),
	} {
		response := e.Do(t, http.MethodPost, "/auth/login", body).Want(401, "INVALID_CREDENTIALS")
		var envelope struct{ Error struct{ Message string } }
		response.Decode(&envelope)
		bodies = append(bodies, envelope.Error.Message)
	}
	for _, message := range bodies {
		if message != bodies[0] {
			t.Errorf("messages differ: %q and %q", message, bodies[0])
		}
	}
	e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", strings.ToUpper(asha.Email), testkit.Password)).Want(200, "")
}

func TestSameEmailInTwoTenantsStaysSeparate(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, globex := e.NewTenant(t, "acme"), e.NewTenant(t, "globex")
	asha := acme.NewUser(t, "asha", rbac.RoleEmployee)
	globex.NewUser(t, "ravi", rbac.RoleEmployee)
	e.Do(t, http.MethodPost, "/auth/login", loginBody("globex", asha.Email, testkit.Password)).Want(401, "INVALID_CREDENTIALS")
}

func TestClientCannotChooseTenantOrRole(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	asha := acme.NewUser(t, "asha", rbac.RoleEmployee)
	body := loginBody("acme", asha.Email, testkit.Password)
	body["role"] = "tenant_admin"
	e.Do(t, http.MethodPost, "/auth/login", body).Want(400, "MALFORMED_REQUEST")
}

func TestAccountLocksAfterRepeatedFailuresAndRecovers(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	asha := e.NewTenant(t, "acme").NewUser(t, "asha", rbac.RoleEmployee)
	for range 10 {
		e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", asha.Email, "wrong password")).Want(401, "INVALID_CREDENTIALS")
	}
	e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", asha.Email, testkit.Password)).Want(401, "INVALID_CREDENTIALS")
	e.Clock.Advance(16 * time.Minute)
	asha.Login(t)
}

func TestAccessTokenIsChecked(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	asha := e.NewTenant(t, "acme").NewUser(t, "asha", rbac.RoleEmployee)
	token := asha.Login(t).AccessToken

	e.Do(t, http.MethodGet, "/auth/me", nil).Want(401, "UNAUTHENTICATED")
	me(t, e, testkit.Bearer("rubbish")).Want(401, "UNAUTHENTICATED")
	parts := strings.Split(token, ".")
	// {"alg":"none","kid":"test"}
	me(t, e, testkit.Bearer("eyJhbGciOiJub25lIiwia2lkIjoidGVzdCJ9."+parts[1]+".")).Want(401, "UNAUTHENTICATED")

	me(t, e, testkit.Bearer(parts[0]+"."+parts[1]+"."+strings.Repeat("A", len(parts[2])))).Want(401, "UNAUTHENTICATED")

	e.Clock.Advance(11 * time.Minute)
	me(t, e, testkit.Bearer(token)).Want(401, "UNAUTHENTICATED")
}

func TestRefreshRotatesAndDetectsReuse(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	asha := e.NewTenant(t, "acme").NewUser(t, "asha", rbac.RoleEmployee)
	first := asha.Login(t)
	var second, retried testkit.Session
	refresh(t, e, first.RefreshToken).Want(200, "").Decode(&second)
	if second.RefreshToken == first.RefreshToken || second.RefreshToken == "" {
		t.Fatal("the refresh token was not rotated")
	}
	// A phone that lost the response may try again at once.
	refresh(t, e, first.RefreshToken).Want(200, "").Decode(&retried)

	// Later use means a copy exists. The whole session ends, for thief and owner alike.
	e.Clock.Advance(time.Minute)
	refresh(t, e, first.RefreshToken).Want(401, "UNAUTHENTICATED")
	refresh(t, e, retried.RefreshToken).Want(401, "UNAUTHENTICATED")
	me(t, e, testkit.Bearer(retried.AccessToken)).Want(401, "UNAUTHENTICATED")

	var reason string
	testkit.Must(t, e.Owner.QueryRow(context.Background(), "SELECT revoke_reason FROM user_sessions").Scan(&reason))
	if reason != "refresh_token_reuse" {
		t.Errorf("revoked because of %q", reason)
	}
}

func TestParallelRefreshLeavesOneUsableToken(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	asha := e.NewTenant(t, "acme").NewUser(t, "asha", rbac.RoleEmployee)
	token := asha.Login(t).RefreshToken
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if r := refresh(t, e, token); r.Status != 200 {
				t.Errorf("got %d", r.Status)
			}
		})
	}
	wg.Wait()
	var unused int
	testkit.Must(t, e.Owner.QueryRow(context.Background(), "SELECT count(*) FROM refresh_tokens WHERE used_at IS NULL").Scan(&unused))
	if unused != 1 {
		t.Errorf("%d unused tokens, want 1", unused)
	}
}

func TestSessionsEndWhenIdleOrOld(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	asha := e.NewTenant(t, "acme").NewUser(t, "asha", rbac.RoleEmployee)
	idle := asha.Login(t)
	e.Clock.Advance(15 * 24 * time.Hour)
	refresh(t, e, idle.RefreshToken).Want(401, "UNAUTHENTICATED")

	active := asha.Login(t)
	for range 2 {
		e.Clock.Advance(13 * 24 * time.Hour)
		refresh(t, e, active.RefreshToken).Want(200, "").Decode(&active)
	}
	// 26 days old and in use. The limit is 30, whatever the use.
	e.Clock.Advance(5 * 24 * time.Hour)
	refresh(t, e, active.RefreshToken).Want(401, "UNAUTHENTICATED")
}

func TestRawSecretsAreNotStored(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	asha := e.NewTenant(t, "acme").NewUser(t, "asha", rbac.RoleEmployee)
	session := asha.Login(t)
	var dump string
	testkit.Must(t, e.Owner.QueryRow(context.Background(), `
		SELECT (SELECT json_agg(r) FROM refresh_tokens r)::text || (SELECT json_agg(s) FROM user_sessions s)::text ||
		       (SELECT json_agg(a) FROM audit_logs a)::text || (SELECT json_agg(o) FROM outbox_events o)::text`).Scan(&dump))
	if strings.Contains(dump, session.RefreshToken) || strings.Contains(dump, session.AccessToken) || strings.Contains(dump, testkit.Password) {
		t.Error("a raw secret is in the database")
	}
}

func TestWebClientGetsRefreshTokenOnlyAsCookie(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	asha := e.NewTenant(t, "acme").NewUser(t, "asha", rbac.RoleEmployee)
	body := loginBody("acme", asha.Email, testkit.Password)
	body["client_type"] = "web"
	response := e.Do(t, http.MethodPost, "/auth/login", body).Want(200, "")
	var session testkit.Session
	response.Decode(&session)
	if session.RefreshToken != "" || len(response.Cookies) != 1 {
		t.Fatalf("body has %q, %d cookies", session.RefreshToken, len(response.Cookies))
	}
	cookie := response.Cookies[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/api/v1/auth" {
		t.Errorf("weak cookie: %s", cookie)
	}
	withCookie := func(r *http.Request) { r.AddCookie(cookie) }
	// A forged cross-site request carries the cookie but cannot add the header.
	e.Do(t, http.MethodPost, "/auth/refresh", nil, withCookie).Want(401, "UNAUTHENTICATED")
	e.Do(t, http.MethodPost, "/auth/refresh", nil, withCookie, func(r *http.Request) { r.Header.Set("X-GatePass-Client", "web") }).Want(200, "")
}

func TestAdministratorMustSetUpSecondFactor(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	admin := e.NewTenant(t, "acme").NewUser(t, "boss", rbac.RoleTenantAdmin)
	pending := admin.Login(t)
	if pending.Next != "mfa_enroll" || pending.RefreshToken != "" {
		t.Fatalf("next %q, refresh token %q", pending.Next, pending.RefreshToken)
	}
	as := testkit.Bearer(pending.AccessToken)
	me(t, e, as).Want(403, "MFA_REQUIRED")
	e.Do(t, http.MethodGet, "/admin/roles", nil, as).Want(403, "MFA_REQUIRED")
	e.Do(t, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": "000000"}, as).Want(409, "MFA_NOT_SET_UP")

	secret := testkit.Enroll(t, e, pending.AccessToken)
	code := secrets.TOTPCode(secret, e.Clock.Now())
	var done testkit.Session
	e.Do(t, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": code}, as).Want(200, "").Decode(&done)
	if done.Next != "none" || done.RefreshToken == "" {
		t.Fatalf("not signed in: %+v", done)
	}
	me(t, e, testkit.Bearer(done.AccessToken)).Want(200, "")

	// Next time the code is asked for. Neither the old code nor a new secret will do.
	again := admin.Login(t)
	if again.Next != "mfa_verify" {
		t.Fatalf("next %q", again.Next)
	}
	as = testkit.Bearer(again.AccessToken)
	e.Do(t, http.MethodPost, "/auth/mfa/enroll", nil, as).Want(409, "MFA_ALREADY_SET_UP")
	e.Do(t, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": code}, as).Want(422, "INVALID_CODE")
	e.Clock.Advance(time.Minute)
	e.Do(t, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": secrets.TOTPCode(secret, e.Clock.Now())}, as).Want(200, "")
}

func TestSecondFactorCannotBeGuessed(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	admin := e.NewTenant(t, "acme").NewUser(t, "boss", rbac.RoleTenantAdmin)
	admin.SignIn(t)
	pending := admin.Login(t)
	guess := map[string]string{"code": "000000"}
	// Ten tries per five minutes. Setting up took one.
	for range 9 {
		e.Do(t, http.MethodPost, "/auth/mfa/verify", guess, testkit.Bearer(pending.AccessToken)).Want(422, "INVALID_CODE")
	}
	e.Do(t, http.MethodPost, "/auth/mfa/verify", guess, testkit.Bearer(pending.AccessToken)).Want(429, "RATE_LIMITED")
	// Wrong codes also count towards the account lock, and knowing the password does not
	// reset that count: one more failure locks the account.
	admin.Login(t)
	e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", admin.Email, "wrong password")).Want(401, "INVALID_CREDENTIALS")
	e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", admin.Email, testkit.Password)).Want(401, "INVALID_CREDENTIALS")
}

func TestLosingAccessTakesEffectAtOnce(t *testing.T) {
	t.Parallel()
	for name, sql := range map[string]string{
		"employee deactivated": "UPDATE employees SET status = 'inactive' WHERE full_name = 'asha'",
		"account suspended":    "UPDATE users SET status = 'suspended' WHERE display_name = 'asha'",
		"tenant suspended":     "UPDATE tenants SET status = 'suspended'",
		"session revoked":      "UPDATE user_sessions SET revoked_at = now()",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := testkit.New(t)
			asha := e.NewTenant(t, "acme").NewUser(t, "asha", rbac.RoleEmployee)
			session := asha.Login(t)
			me(t, e, testkit.Bearer(session.AccessToken)).Want(200, "")
			_, err := e.Owner.Exec(context.Background(), sql)
			testkit.Must(t, err)
			me(t, e, testkit.Bearer(session.AccessToken)).Want(401, "UNAUTHENTICATED")
			refresh(t, e, session.RefreshToken).Want(401, "UNAUTHENTICATED")
			if name != "session revoked" {
				e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", asha.Email, testkit.Password)).Want(401, "INVALID_CREDENTIALS")
			}
		})
	}
}

func TestOwnSessions(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	asha, ravi := acme.NewUser(t, "asha", rbac.RoleEmployee), acme.NewUser(t, "ravi", rbac.RoleEmployee)
	one, two := asha.Login(t), testkit.Bearer(asha.Login(t).AccessToken)
	var list struct {
		Items []struct {
			ID      string
			Current bool
		}
	}
	e.Do(t, http.MethodGet, "/auth/sessions", nil, two).Want(200, "").Decode(&list)
	if len(list.Items) != 2 {
		t.Fatalf("%d sessions", len(list.Items))
	}
	other := list.Items[0].ID
	if list.Items[0].Current {
		other = list.Items[1].ID
	}
	e.Do(t, http.MethodDelete, "/auth/sessions/"+other, nil, testkit.Bearer(ravi.Login(t).AccessToken)).Want(404, "NOT_FOUND")
	e.Do(t, http.MethodDelete, "/auth/sessions/"+other, nil, two).Want(204, "")
	me(t, e, testkit.Bearer(one.AccessToken)).Want(401, "UNAUTHENTICATED")
	e.Do(t, http.MethodPost, "/auth/logout", nil, two).Want(204, "")
	me(t, e, two).Want(401, "UNAUTHENTICATED")
}

func TestOldestSessionsGiveWay(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	asha := e.NewTenant(t, "acme").NewUser(t, "asha", rbac.RoleEmployee)
	first := asha.Login(t)
	for range 10 {
		e.Clock.Advance(time.Second)
		asha.Login(t)
	}
	me(t, e, testkit.Bearer(first.AccessToken)).Want(401, "UNAUTHENTICATED")
}

// linkToken reads the token that the worker would send.
func linkToken(t *testing.T, e *testkit.Env, purpose string) string {
	t.Helper()
	return link(t, e, purpose).Token
}

// link reads the newest message with a password link.
func link(t *testing.T, e *testkit.Env, purpose string) auth.PasswordLinkSecret {
	t.Helper()
	var id, tenant string
	var sealed []byte
	testkit.Must(t, e.Owner.QueryRow(context.Background(), `SELECT id, tenant_id, secret_ciphertext FROM outbox_events
		WHERE event_type = $1 AND payload ->> 'purpose' = $2 ORDER BY created_at DESC LIMIT 1`, auth.EventPasswordLink, purpose).Scan(&id, &tenant, &sealed))
	plain, err := e.Box.Open(sealed, parseID(t, tenant), "outbox:"+id)
	testkit.Must(t, err)
	var secret auth.PasswordLinkSecret
	testkit.Must(t, json.Unmarshal(plain, &secret))
	return secret
}

func TestInvitationAndPasswordReset(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.NewTenant(t, "acme")
	admin := "admin@acme.example"
	set := func(token, password string) *testkit.Response {
		return e.Do(t, http.MethodPost, "/auth/password/set", map[string]string{"token": token, "password": password})
	}
	invitation := linkToken(t, e, auth.Invitation)
	set(invitation, "short").Want(422, "INVALID_REQUEST")
	set(invitation, "aaaaaaaaaaaaaaaa").Want(422, "INVALID_REQUEST")
	set(invitation, "first good password").Want(204, "")
	set(invitation, "first good password").Want(422, "INVALID_LINK")
	e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", admin, "first good password")).Want(200, "")

	forgot := func(identifier string) {
		t.Helper()
		e.Do(t, http.MethodPost, "/auth/password/forgot", map[string]string{"tenant": "acme", "identifier": identifier}).Want(202, "")
	}
	forgot("nobody@acme.example") // The same answer as for an account that exists.
	forgot(admin)
	superseded := linkToken(t, e, auth.PasswordReset)
	forgot(admin)
	set(superseded, "second good password").Want(422, "INVALID_LINK")
	reset := linkToken(t, e, auth.PasswordReset)
	e.Clock.Advance(31 * time.Minute)
	set(reset, "second good password").Want(422, "INVALID_LINK")
	forgot(admin)
	set(linkToken(t, e, auth.PasswordReset), "second good password").Want(204, "")
	e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", admin, "first good password")).Want(401, "INVALID_CREDENTIALS")
	e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", admin, "second good password")).Want(200, "")
}

func TestExpiredInvitationCanBeReplaced(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.NewTenant(t, "acme")
	invitation := linkToken(t, e, auth.Invitation)
	e.Clock.Advance(8 * 24 * time.Hour)
	body := map[string]string{"token": invitation, "password": "first good password"}
	e.Do(t, http.MethodPost, "/auth/password/set", body).Want(422, "INVALID_LINK")
	e.Do(t, http.MethodPost, "/auth/password/forgot", map[string]string{"tenant": "acme", "identifier": "admin@acme.example"}).Want(202, "")
	body["token"] = linkToken(t, e, auth.PasswordReset)
	e.Do(t, http.MethodPost, "/auth/password/set", body).Want(204, "")
	e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", "admin@acme.example", "first good password")).Want(200, "")
}

func TestPasswordResetEndsSessions(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	asha := e.NewTenant(t, "acme").NewUser(t, "asha", rbac.RoleEmployee)
	session := asha.Login(t)
	e.Do(t, http.MethodPost, "/auth/password/forgot", map[string]string{"tenant": "acme", "identifier": asha.Email}).Want(202, "")
	e.Do(t, http.MethodPost, "/auth/password/set", map[string]string{"token": linkToken(t, e, auth.PasswordReset), "password": "a brand new password"}).Want(204, "")
	me(t, e, testkit.Bearer(session.AccessToken)).Want(401, "UNAUTHENTICATED")
}

func TestLoginIsRateLimited(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.NewTenant(t, "acme")
	for i := range 100 {
		e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", fmt.Sprintf("rubbish%d", i), "x")).Want(401, "INVALID_CREDENTIALS")
	}
	e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", "rubbish", "x")).Want(429, "RATE_LIMITED")
}
