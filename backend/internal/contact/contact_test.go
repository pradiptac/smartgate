package contact

import "testing"

func TestNormalize(t *testing.T) {
	for _, test := range []struct {
		kind     Type
		in, want string
	}{
		{Mobile, "98765 43210", "+919876543210"},
		{Mobile, "+91-98765-43210", "+919876543210"},
		{Mobile, "+1 (202) 555-0143", "+12025550143"},
		{Mobile, "12345", ""},
		{Mobile, "", ""},
		{Mobile, "a@example.com", ""},
		{Email, " Asha.Menon@Example.COM ", "asha.menon@example.com"},
		{Email, "Asha <asha@example.com>", ""},
		{Email, "asha@example.com\r\nBcc: x@example.com", ""},
		{Email, "asha", ""},
		{Type("fax"), "123", ""},
	} {
		got, ok := Normalize(test.kind, test.in, "IN")
		if got != test.want || ok != (test.want != "") {
			t.Errorf("Normalize(%s, %q) = %q, %v; want %q", test.kind, test.in, got, ok, test.want)
		}
	}
}
