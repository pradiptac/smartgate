package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/pradiptac/smartgate/backend/api"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

type challenge struct {
	ID uuid.UUID `json:"challenge_id"`
}

func startChallenge(t *testing.T, e *testkit.Env, tenant, kind, value string) challenge {
	t.Helper()
	var c challenge
	e.Do(t, http.MethodPost, "/auth/visitor/challenge", map[string]string{"tenant": tenant, "type": kind, "value": value}).Want(201, "").Decode(&c)
	return c
}

func sentCode(t *testing.T, e *testkit.Env, tenant uuid.UUID) contact.ChallengeSecret {
	t.Helper()
	var id string
	var sealed []byte
	testkit.Must(t, e.Owner.QueryRow(context.Background(), `SELECT id, secret_ciphertext FROM outbox_events
		WHERE event_type = $1 AND tenant_id = $2 ORDER BY created_at DESC LIMIT 1`, contact.EventChallenge, tenant).Scan(&id, &sealed))
	plain, err := e.Box.Open(sealed, tenant, "outbox:"+id)
	testkit.Must(t, err)
	var secret contact.ChallengeSecret
	testkit.Must(t, json.Unmarshal(plain, &secret))
	return secret
}

func verifyCode(t *testing.T, e *testkit.Env, tenant string, id uuid.UUID, code string) *testkit.Response {
	t.Helper()
	return e.Do(t, http.MethodPost, "/auth/visitor/verify", map[string]any{"tenant": tenant, "challenge_id": id, "code": code})
}

func wrong(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func contacts(e *testkit.Env) *contact.Service {
	return &contact.Service{DB: e.App, Box: e.Box, Region: "IN", Now: e.Clock.Now, Limiter: ratelimit.New(nil, slog.New(slog.DiscardHandler))}
}

func TestVisitorVerifiesMobileOrEmail(t *testing.T) {
	t.Parallel()
	for kind, value := range map[string]string{"mobile": "98765 43210", "email": "Visitor@Example.com"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			e := testkit.New(t)
			acme, globex := e.NewTenant(t, "acme"), e.NewTenant(t, "globex")
			c := startChallenge(t, e, "acme", kind, value)
			sent := sentCode(t, e, acme.TenantID)
			verifyCode(t, e, "globex", c.ID, sent.Code).Want(422, "INVALID_CODE")
			var verification struct {
				Token string `json:"verification_token"`
			}
			verifyCode(t, e, "acme", c.ID, sent.Code).Want(200, "").Decode(&verification)
			verifyCode(t, e, "acme", c.ID, sent.Code).Want(422, "INVALID_CODE")

			// The token is good for one use, by this tenant, for this contact.
			service := contacts(e)
			use := func(tenant uuid.UUID, value string) error {
				return e.App.InTenant(context.Background(), tenant, func(q *db.Queries) error {
					return service.Use(context.Background(), q, tenant, contact.Type(kind), value, verification.Token)
				})
			}
			other := map[string]string{"mobile": "98765 43211", "email": "other@example.com"}[kind]
			if err := use(acme.TenantID, other); !errors.Is(err, contact.ErrUnverified) {
				t.Errorf("another contact: %v", err)
			}
			if err := use(globex.TenantID, value); !errors.Is(err, contact.ErrUnverified) {
				t.Errorf("another tenant: %v", err)
			}
			if err := use(acme.TenantID, value); err != nil {
				t.Errorf("first use: %v", err)
			}
			if err := use(acme.TenantID, value); !errors.Is(err, contact.ErrUnverified) {
				t.Errorf("second use: %v", err)
			}
		})
	}
}

func TestVerificationTokenExpires(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	c := startChallenge(t, e, "acme", "email", "v@example.com")
	var verification struct {
		Token string `json:"verification_token"`
	}
	verifyCode(t, e, "acme", c.ID, sentCode(t, e, acme.TenantID).Code).Want(200, "").Decode(&verification)
	e.Clock.Advance(31 * time.Minute)
	err := e.App.InTenant(context.Background(), acme.TenantID, func(q *db.Queries) error {
		return contacts(e).Use(context.Background(), q, acme.TenantID, contact.Email, "v@example.com", verification.Token)
	})
	if !errors.Is(err, contact.ErrUnverified) {
		t.Fatalf("got %v", err)
	}
}

func TestCodeExpiresAndIsReplaced(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	expired := startChallenge(t, e, "acme", "email", "one@example.com")
	code := sentCode(t, e, acme.TenantID).Code
	e.Clock.Advance(11 * time.Minute)
	verifyCode(t, e, "acme", expired.ID, code).Want(422, "INVALID_CODE")
}

func TestCodeCannotBeGuessedEvenInParallel(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	c := startChallenge(t, e, "acme", "email", "v@example.com")
	code := sentCode(t, e, acme.TenantID).Code
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { verifyCode(t, e, "acme", c.ID, wrong(code)) })
	}
	wg.Wait()
	var attempts int
	testkit.Must(t, e.Owner.QueryRow(context.Background(), "SELECT attempts FROM contact_challenges").Scan(&attempts))
	if attempts != 5 {
		t.Errorf("%d attempts were compared, want 5", attempts)
	}
	verifyCode(t, e, "acme", c.ID, code).Want(422, "INVALID_CODE")
}

func TestCodeIsAcceptedOnceInParallel(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	c := startChallenge(t, e, "acme", "email", "v@example.com")
	code := sentCode(t, e, acme.TenantID).Code
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if verifyCode(t, e, "acme", c.ID, code).Status == 200 {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Errorf("accepted %d times", accepted.Load())
	}
}

func TestSendingIsLimitedAndValidated(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.NewTenant(t, "acme")
	send := func(tenant, kind, value string) *testkit.Response {
		return e.Do(t, http.MethodPost, "/auth/visitor/challenge", map[string]string{"tenant": tenant, "type": kind, "value": value})
	}
	send("acme", "mobile", "12345").Want(422, "INVALID_REQUEST")
	send("acme", "fax", "9876543210").Want(422, "INVALID_REQUEST")
	send("nowhere", "mobile", "9876543210").Want(404, "TENANT_NOT_FOUND")
	send("acme", "mobile", "9876543210").Want(201, "")
	// The same number, written differently.
	send("acme", "mobile", "+91 98765-43210").Want(429, "RATE_LIMITED")
}

func TestCodeAndContactAreNotStoredReadably(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	startChallenge(t, e, "acme", "mobile", "9876543210")
	code := sentCode(t, e, acme.TenantID).Code
	var found bool
	testkit.Must(t, e.Owner.QueryRow(context.Background(), `
		SELECT strpos((SELECT json_agg(c)::text FROM contact_challenges c), '9876543210') > 0
		    OR strpos((SELECT string_agg(payload::text || coalesce(encode(secret_ciphertext, 'escape'), ''), '') FROM outbox_events), '9876543210') > 0
		    OR strpos((SELECT string_agg(payload::text, '') FROM outbox_events), $1) > 0`, code).Scan(&found))
	if found {
		t.Error("the code or the number is readable in the database")
	}
}

func TestPublicConfig(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.NewTenant(t, "acme")
	e.Do(t, http.MethodGet, "/public/acme/config", nil).Want(200, "")
	e.Do(t, http.MethodGet, "/public/nowhere/config", nil).Want(404, "TENANT_NOT_FOUND")
	_, err := e.Owner.Exec(context.Background(), "UPDATE tenants SET status = 'suspended'")
	testkit.Must(t, err)
	e.Do(t, http.MethodGet, "/public/acme/config", nil).Want(404, "TENANT_NOT_FOUND")
}

func TestContractListsExactlyTheRoutes(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	contract, err := openapi3.NewLoader().LoadFromData(api.Contract)
	testkit.Must(t, err)
	testkit.Must(t, contract.Validate(context.Background()))
	documented := map[string]bool{}
	for path, item := range contract.Paths.Map() {
		for method := range item.Operations() {
			documented[method+" /api/v1"+path] = true
		}
	}
	testkit.Must(t, chi.Walk(e.Handler.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if route == "/healthz" || route == "/readyz" {
			return nil
		}
		if !documented[method+" "+route] {
			t.Errorf("%s %s is not in the contract", method, route)
		}
		delete(documented, method+" "+route)
		return nil
	}))
	for operation := range documented {
		t.Errorf("%s is in the contract but not served", operation)
	}
}
