package config

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestLoadReportsEveryProblem(t *testing.T) {
	// The shell that runs the tests may have these set.
	for _, name := range []string{"GATEPASS_API_DATABASE_URL", "GATEPASS_REDIS_URL", "GATEPASS_JWT_KEYS", "GATEPASS_ENCRYPTION_KEYS", "GATEPASS_LOOKUP_KEY", "GATEPASS_STORAGE_BUCKET", "GATEPASS_STORAGE_ACCESS_KEY", "GATEPASS_STORAGE_SECRET_KEY"} {
		t.Setenv(name, "")
	}
	t.Setenv("GATEPASS_ENV", "production")
	t.Setenv("GATEPASS_SECURE_COOKIES", "false")
	t.Setenv("GATEPASS_ALLOWED_ORIGINS", "https://ok.example, *")
	t.Setenv("GATEPASS_TRUSTED_PROXIES", "everyone")
	_, err := Load(API)
	if err == nil {
		t.Fatal("accepted")
	}
	for _, name := range []string{
		"GATEPASS_API_DATABASE_URL", "GATEPASS_REDIS_URL", "GATEPASS_JWT_KEYS", "GATEPASS_ENCRYPTION_KEYS",
		"GATEPASS_LOOKUP_KEY", "GATEPASS_STORAGE_BUCKET", "GATEPASS_STORAGE_SECRET_KEY", "GATEPASS_SECURE_COOKIES", "GATEPASS_ALLOWED_ORIGINS", "GATEPASS_TRUSTED_PROXIES",
	} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("%s is not reported", name)
		}
	}
}

func TestCookiesAreSecureOutsideDevelopment(t *testing.T) {
	for _, name := range []string{"GATEPASS_API_DATABASE_URL", "GATEPASS_REDIS_URL", "GATEPASS_JWT_KEYS", "GATEPASS_ENCRYPTION_KEYS", "GATEPASS_LOOKUP_KEY", "GATEPASS_STORAGE_BUCKET", "GATEPASS_STORAGE_ACCESS_KEY", "GATEPASS_STORAGE_SECRET_KEY"} {
		t.Setenv(name, "x")
	}
	for environment, want := range map[string]bool{"development": false, "staging": true, "production": true} {
		t.Setenv("GATEPASS_ENV", environment)
		c, err := Load(API)
		if err != nil || c.SecureCookies != want {
			t.Errorf("%s: %v, %v", environment, c, err)
		}
	}
}

func TestFilesAreAlwaysScannedOutsideDevelopment(t *testing.T) {
	t.Setenv("GATEPASS_CLAMAV_ADDRESS", "")
	for environment, want := range map[string]bool{"development": false, "staging": true, "production": true} {
		t.Setenv("GATEPASS_ENV", environment)
		_, err := Load(Worker)
		if got := err != nil && strings.Contains(err.Error(), "GATEPASS_CLAMAV_ADDRESS"); got != want {
			t.Errorf("%s: %v", environment, err)
		}
	}
}

func TestDevelopmentMailboxIsRefusedInProduction(t *testing.T) {
	t.Setenv("GATEPASS_ENV", "production")
	t.Setenv("GATEPASS_SMS_PROVIDER", "mailbox")
	if _, err := Load(Worker); err == nil || !strings.Contains(err.Error(), "GATEPASS_SMS_PROVIDER") {
		t.Errorf("got %v", err)
	}
}

func TestPublishedKeysAreRefusedOutsideDevelopment(t *testing.T) {
	example, err := os.ReadFile("../../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"GATEPASS_JWT_KEYS", "GATEPASS_ENCRYPTION_KEYS", "GATEPASS_LOOKUP_KEY"} {
		t.Setenv(name, string(regexp.MustCompile(`(?m)^` + name + `=(.+)$`).FindSubmatch(example)[1]))
		for environment, want := range map[string]bool{"development": false, "staging": true, "production": true} {
			t.Setenv("GATEPASS_ENV", environment)
			_, err := Load(API)
			if got := err != nil && strings.Contains(err.Error(), name+" has a key from .env.example"); got != want {
				t.Errorf("%s, %s: %v", environment, name, err)
			}
		}
	}
}

func TestMicrosoftAddressMustBeSafe(t *testing.T) {
	for _, c := range []struct {
		environment, address string
		bad                  bool
	}{
		{"production", "", false},
		{"production", "https://login.microsoftonline.us", false},
		{"production", "http://login.example", true},
		{"production", "https://login.example/path", true},
		{"development", "http://localhost:3005", false},
	} {
		t.Setenv("GATEPASS_ENV", c.environment)
		t.Setenv("GATEPASS_MICROSOFT_LOGIN_URL", c.address)
		_, err := Load(API)
		if got := err != nil && strings.Contains(err.Error(), "GATEPASS_MICROSOFT_LOGIN_URL"); got != c.bad {
			t.Errorf("%s in %s: %v", c.address, c.environment, err)
		}
	}
}
