package secrets

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func key(b string) string { return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(b, 32))) }

func box(t *testing.T, keys string) *Box {
	t.Helper()
	b, err := NewBox(keys, key("z"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSealedValueOpensOnlyInItsOwnContext(t *testing.T) {
	b, tenant := box(t, "a:"+key("a")), uuid.New()
	sealed := b.Seal([]byte("secret"), tenant, "row:1")
	if got, err := b.Open(sealed, tenant, "row:1"); err != nil || string(got) != "secret" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := b.Open(sealed, uuid.New(), "row:1"); err == nil {
		t.Error("opened for another tenant")
	}
	if _, err := b.Open(sealed, tenant, "row:2"); err == nil {
		t.Error("opened for another row")
	}
	for i := range sealed {
		changed := append([]byte{}, sealed...)
		changed[i] ^= 1
		if _, err := b.Open(changed, tenant, "row:1"); err == nil {
			t.Errorf("opened with byte %d changed", i)
		}
	}
	for n := range sealed {
		if _, err := b.Open(sealed[:n], tenant, "row:1"); err == nil {
			t.Errorf("opened when cut to %d bytes", n)
		}
	}
}

func TestOldValuesOpenAfterKeyRotation(t *testing.T) {
	tenant := uuid.New()
	sealed := box(t, "old:"+key("a")).Seal([]byte("x"), tenant, "c")
	if _, err := box(t, "new:"+key("b")+",old:"+key("a")).Open(sealed, tenant, "c"); err != nil {
		t.Error(err)
	}
	if _, err := box(t, "new:"+key("b")).Open(sealed, tenant, "c"); err == nil {
		t.Error("opened without the old key")
	}
}

func TestKeysAreValidated(t *testing.T) {
	for _, keys := range []string{"", "a", "a:short", ":" + key("a"), "a:" + key("a") + ",a:" + key("b")} {
		if _, _, err := ParseKeys(keys); err == nil {
			t.Errorf("accepted %q", keys)
		}
	}
}

func TestLookupDependsOnTenantAndPurpose(t *testing.T) {
	b, tenant := box(t, "a:"+key("a")), uuid.New()
	base := b.Lookup(tenant, "contact:mobile", "+919876543210")
	if !Equal(base, b.Lookup(tenant, "contact:mobile", "+919876543210")) {
		t.Error("not repeatable")
	}
	if Equal(base, b.Lookup(uuid.New(), "contact:mobile", "+919876543210")) || Equal(base, b.Lookup(tenant, "login", "+919876543210")) {
		t.Error("the same value matches in another tenant or purpose")
	}
}

func TestTenantTokenCannotBeMovedToAnotherTenant(t *testing.T) {
	tenant := uuid.New()
	token, hash := NewTenantToken(tenant)
	if got, ok := TokenTenant(token); !ok || got != tenant {
		t.Fatalf("got %s", got)
	}
	_, random, _ := strings.Cut(token, ".")
	other := strings.ReplaceAll(uuid.NewString(), "-", "") + "." + random
	if Equal(hash, HashToken(other)) {
		t.Error("the hash does not cover the tenant")
	}
	for _, bad := range []string{"", ".", "abc.def", strings.Repeat("0", 32) + ".x", token + strings.Repeat("x", 100)} {
		if _, ok := TokenTenant(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestPassword(t *testing.T) {
	hash := HashPassword("correct horse battery")
	if !CheckPassword("correct horse battery", &hash) || CheckPassword("wrong", &hash) || CheckPassword("decoy", nil) {
		t.Error("wrong verdict")
	}
	for _, bad := range []string{"", "x", "$argon2id$v=19$m=1,t=1,p=1$$", "$argon2id$v=1$m=19456,t=2,p=1$AAAA$AAAA"} {
		if CheckPassword("x", &bad) {
			t.Errorf("accepted hash %q", bad)
		}
	}
}

// The vectors are from RFC 6238, appendix B, cut to six digits.
func TestTOTPMatchesTheStandard(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got := TOTPCode(secret, time.Unix(unix, 0)); got != want {
			t.Errorf("at %d: got %s, want %s", unix, got, want)
		}
	}
}

func TestTOTPCodeWorksOnceAndOnlyNearItsTime(t *testing.T) {
	secret, now := NewTOTPSecret(), time.Unix(1_800_000_000, 0)
	code := TOTPCode(secret, now)
	step, ok := MatchTOTP(secret, code, now, 0)
	if !ok {
		t.Fatal("current code refused")
	}
	if _, ok := MatchTOTP(secret, code, now, step); ok {
		t.Error("code accepted twice")
	}
	if _, ok := MatchTOTP(secret, code, now.Add(30*time.Second), 0); !ok {
		t.Error("one step of clock difference refused")
	}
	if _, ok := MatchTOTP(secret, code, now.Add(90*time.Second), 0); ok {
		t.Error("old code accepted")
	}
}
