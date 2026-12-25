// Package contact normalizes mobile numbers and email addresses, and verifies that a
// visitor controls one.
package contact

import (
	"net/mail"
	"strings"

	"github.com/nyaruka/phonenumbers"
)

// Type is a kind of contact.
type Type string

// The contact types.
const (
	Mobile Type = "mobile"
	Email  Type = "email"
)

// Normalize returns the canonical form: E.164 for a mobile number, lower case for an
// email address. Numbers without a country code are read as numbers of the region.
func Normalize(t Type, value, region string) (string, bool) {
	value = strings.TrimSpace(value)
	switch t {
	case Mobile:
		number, err := phonenumbers.Parse(value, region)
		if err != nil || !phonenumbers.IsValidNumber(number) {
			return "", false
		}
		return phonenumbers.Format(number, phonenumbers.E164), true
	case Email:
		address, err := mail.ParseAddress(value)
		if err != nil || address.Address != value || len(value) > 254 {
			return "", false
		}
		return strings.ToLower(value), true
	}
	return "", false
}

// Guess normalizes a sign-in name that may be either type.
func Guess(value, region string) (Type, string, bool) {
	t := Mobile
	if strings.Contains(value, "@") {
		t = Email
	}
	normalized, ok := Normalize(t, value, region)
	return t, normalized, ok
}
