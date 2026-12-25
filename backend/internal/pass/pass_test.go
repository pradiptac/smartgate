package pass

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

func TestCheck(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)
	good := Record{
		Status: "active", TenantStatus: "active", BookingStatus: "approved", IdentityReviewStatus: "verified",
		ValidFrom: now.Add(-time.Minute), ValidUntil: now.Add(time.Minute),
	}
	for name, c := range map[string]struct {
		change func(*Record)
		want   State
		shows  bool
	}{
		"good":                       {func(*Record) {}, Ready, true},
		"no identity check needed":   {func(r *Record) { r.IdentityReviewStatus = "not_required" }, Ready, true},
		"at the first moment":        {func(r *Record) { r.ValidFrom = now }, Ready, true},
		"before the first moment":    {func(r *Record) { r.ValidFrom = now.Add(1) }, TooEarly, true},
		"at the last moment":         {func(r *Record) { r.ValidUntil = now }, Expired, false},
		"marked as expired":          {func(r *Record) { r.Status = "expired" }, Expired, false},
		"revoked":                    {func(r *Record) { r.Status = "revoked" }, Revoked, false},
		"revoked and out of time":    {func(r *Record) { r.Status, r.ValidUntil = "revoked", now }, Revoked, false},
		"used":                       {func(r *Record) { r.Status = "consumed" }, Used, true},
		"used, needed for leaving":   {func(r *Record) { r.Status, r.ValidUntil = "consumed", now }, Used, true},
		"identity not checked":       {func(r *Record) { r.IdentityReviewStatus = "pending" }, IdentityRequired, true},
		"identity refused":           {func(r *Record) { r.IdentityReviewStatus = "rejected" }, IdentityRejected, true},
		"identity open and too soon": {func(r *Record) { r.IdentityReviewStatus, r.ValidFrom = "pending", now.Add(1) }, IdentityRequired, true},
		"booking cancelled":          {func(r *Record) { r.BookingStatus = "cancelled" }, Closed, false},
		"organization suspended":     {func(r *Record) { r.TenantStatus = "suspended" }, Closed, false},
		"used, then suspended":       {func(r *Record) { r.Status, r.TenantStatus = "consumed", "suspended" }, Closed, false},
	} {
		r := good
		c.change(&r)
		if got := Check(r, now); got != c.want || got.shows() != c.shows {
			t.Errorf("%s: %s, shows %v", name, got, got.shows())
		}
	}
}

func key(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }

func TestToken(t *testing.T) {
	t.Parallel()
	box, err := secrets.NewBox("test:"+key(1), key(2))
	if err != nil {
		t.Fatal(err)
	}
	tenant, id := uuid.New(), uuid.New()
	token, hash := Token(box, tenant, id)
	again, _ := Token(box, tenant, id)
	if token != again || len(hash) != 32 {
		t.Errorf("token %q, then %q, hash of %d bytes", token, again, len(hash))
	}
	_, secret, _ := strings.Cut(token, ".")
	if len(secret) != 43 { // 256 bits
		t.Errorf("the secret has %d characters", len(secret))
	}
	for name, other := range map[string]func() (string, []byte){
		"pass":    func() (string, []byte) { return Token(box, tenant, uuid.New()) },
		"tenant":  func() (string, []byte) { return Token(box, uuid.New(), id) },
		"purpose": func() (string, []byte) { return box.DerivedTenantToken(tenant, "booking-link", id) },
	} {
		if value, _ := other(); strings.HasSuffix(value, secret) {
			t.Errorf("another %s has the same secret", name)
		}
	}
	if strings.Contains(token, id.String()) {
		t.Error("the token shows the ID that it was made from")
	}
	if url := URL("https://visit.example/", token); url != "https://visit.example/p#"+token {
		t.Errorf("code %q", url)
	}
}

func TestNumbers(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for range 1000 {
		n := newNumber()
		if len(n) != 9 || n[4] != '-' || strings.ContainsAny(n, "01ILO") || seen[n] {
			t.Fatalf("number %q", n)
		}
		seen[n] = true
	}
}
