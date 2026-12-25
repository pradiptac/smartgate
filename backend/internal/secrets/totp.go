package secrets

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 and every authenticator app use SHA-1.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

const totpPeriod = 30

// NewTOTPSecret returns a random 160-bit secret.
func NewTOTPSecret() []byte {
	secret := make([]byte, 20)
	rand.Read(secret) // Never fails since Go 1.24.
	return secret
}

// EncodeTOTPSecret returns the form that a person can type into an authenticator app.
func EncodeTOTPSecret(secret []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
}

// TOTPURL returns the address that authenticator apps read from a QR code.
func TOTPURL(secret []byte, issuer, account string) string {
	query := url.Values{"secret": {EncodeTOTPSecret(secret)}, "issuer": {issuer}}
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + query.Encode()
}

// TOTPCode returns the code for a moment.
func TOTPCode(secret []byte, at time.Time) string { return totp(secret, at.Unix()/totpPeriod) }

// MatchTOTP finds the time step that a code belongs to. It allows one step of clock
// difference and refuses steps up to lastStep, so that a code works only once.
func MatchTOTP(secret []byte, code string, at time.Time, lastStep int64) (step int64, ok bool) {
	now := at.Unix() / totpPeriod
	for candidate := now - 1; candidate <= now+1; candidate++ {
		if subtle.ConstantTimeCompare([]byte(totp(secret, candidate)), []byte(code)) == 1 && candidate > lastStep {
			step, ok = candidate, true
		}
	}
	return step, ok
}

func totp(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	binary.Write(mac, binary.BigEndian, step) //nolint:errcheck,gosec // A hash never fails to write.
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[offset:])&0x7fffffff)%1_000_000)
}
