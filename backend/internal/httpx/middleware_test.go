package httpx

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIPBelievesOnlyTrustedProxies(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for name, test := range map[string]struct{ remote, forwarded, want string }{
		"direct client":                 {"203.0.113.7:1000", "", "203.0.113.7"},
		"direct client invents a hop":   {"203.0.113.7:1000", "198.51.100.1", "203.0.113.7"},
		"through a proxy":               {"10.0.0.1:1000", "198.51.100.1", "198.51.100.1"},
		"through two proxies":           {"10.0.0.1:1000", "198.51.100.1, 10.0.0.2", "198.51.100.1"},
		"client invents a hop in front": {"10.0.0.1:1000", "1.1.1.1, 198.51.100.1", "198.51.100.1"},
		"rubbish":                       {"10.0.0.1:1000", "unknown", "10.0.0.1"},
	} {
		r := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
		r.RemoteAddr = test.remote
		if test.forwarded != "" {
			r.Header.Set("X-Forwarded-For", test.forwarded)
		}
		if got := clientIP(r, trusted); got.String() != test.want {
			t.Errorf("%s: got %s, want %s", name, got, test.want)
		}
	}
}
