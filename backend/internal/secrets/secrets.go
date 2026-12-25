// Package secrets encrypts, hashes and generates secret values.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/google/uuid"
)

const keySize = 32

// ParseKeys reads "id:base64,id:base64". The first key is used for new values and the
// rest only to read old ones, which is how a key is rotated.
func ParseKeys(text string) (ids []string, keys map[string][]byte, err error) {
	keys = map[string][]byte{}
	for item := range strings.SplitSeq(text, ",") {
		id, encoded, ok := strings.Cut(strings.TrimSpace(item), ":")
		if !ok || id == "" || len(id) > 32 {
			return nil, nil, errors.New("keys must look like id:base64")
		}
		key, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(key) != keySize {
			return nil, nil, fmt.Errorf("key %q must be %d bytes in base64", id, keySize)
		}
		if _, exists := keys[id]; exists {
			return nil, nil, fmt.Errorf("key %q appears twice", id)
		}
		ids = append(ids, id)
		keys[id] = key
	}
	return ids, keys, nil
}

// Box encrypts values and computes keyed lookup hashes.
type Box struct {
	current string
	ciphers map[string]cipher.AEAD
	lookup  []byte
}

// NewBox builds a Box from the encryption keys and the lookup key.
func NewBox(encryptionKeys, lookupKey string) (*Box, error) {
	ids, keys, err := ParseKeys(encryptionKeys)
	if err != nil {
		return nil, fmt.Errorf("encryption keys: %w", err)
	}
	lookup, err := base64.StdEncoding.DecodeString(lookupKey)
	if err != nil || len(lookup) != keySize {
		return nil, fmt.Errorf("lookup key must be %d bytes in base64", keySize)
	}
	box := &Box{current: ids[0], ciphers: map[string]cipher.AEAD{}, lookup: lookup}
	for id, key := range keys {
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		if box.ciphers[id], err = cipher.NewGCM(block); err != nil {
			return nil, err
		}
	}
	return box, nil
}

// Seal encrypts a value. The context, such as a table and row ID, must be given again to
// open it, so a ciphertext copied to another row or tenant is useless.
func (b *Box) Seal(plaintext []byte, tenantID uuid.UUID, context string) []byte {
	aead := b.ciphers[b.current]
	nonce := make([]byte, aead.NonceSize())
	rand.Read(nonce)                                          // Never fails since Go 1.24.
	out := append([]byte{byte(len(b.current))}, b.current...) //nolint:gosec // NewBox limits the ID to 32 bytes.
	out = append(out, nonce...)
	return aead.Seal(out, nonce, plaintext, additionalData(tenantID, context))
}

// Open decrypts a value from Seal.
func (b *Box) Open(ciphertext []byte, tenantID uuid.UUID, context string) ([]byte, error) {
	fail := errors.New("cannot decrypt value")
	if len(ciphertext) == 0 || len(ciphertext) < 1+int(ciphertext[0]) {
		return nil, fail
	}
	id, rest := ciphertext[1:1+ciphertext[0]], ciphertext[1+ciphertext[0]:]
	aead, ok := b.ciphers[string(id)]
	if !ok || len(rest) < aead.NonceSize() {
		return nil, fail
	}
	plaintext, err := aead.Open(nil, rest[:aead.NonceSize()], rest[aead.NonceSize():], additionalData(tenantID, context))
	if err != nil {
		return nil, fail
	}
	return plaintext, nil
}

func additionalData(tenantID uuid.UUID, context string) []byte {
	return append(tenantID[:], context...)
}

// Lookup returns a keyed hash for exact matching and for secrets with few possible
// values. The purpose and tenant are part of it, so equal inputs do not match elsewhere.
func (b *Box) Lookup(tenantID uuid.UUID, purpose, value string) []byte {
	mac := hmac.New(sha256.New, b.lookup)
	mac.Write(tenantID[:])
	mac.Write([]byte(purpose))
	mac.Write([]byte{0})
	mac.Write([]byte(value))
	return mac.Sum(nil)
}

// Equal compares two hashes in constant time.
func Equal(a, b []byte) bool { return hmac.Equal(a, b) }

// NewToken returns a random 256-bit token and the hash to store.
func NewToken() (token string, hash []byte) {
	raw := make([]byte, 32)
	rand.Read(raw) // Never fails since Go 1.24.
	token = base64.RawURLEncoding.EncodeToString(raw)
	return token, HashToken(token)
}

// HashToken hashes a token that has enough randomness to need no key.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// NewTenantToken is NewToken with the tenant ID in front, for staff tokens that arrive
// before the tenant is known. The hash covers the prefix, so it cannot be swapped.
func NewTenantToken(tenantID uuid.UUID) (token string, hash []byte) {
	random, _ := NewToken()
	token = hex.EncodeToString(tenantID[:]) + "." + random
	return token, HashToken(token)
}

// DerivedTenantToken is a tenant token that can be made again from the same purpose and ID,
// so a message can carry it later although only its hash is stored. Nobody can make one
// without the lookup key.
func (b *Box) DerivedTenantToken(tenantID uuid.UUID, purpose string, id uuid.UUID) (token string, hash []byte) {
	token = hex.EncodeToString(tenantID[:]) + "." + base64.RawURLEncoding.EncodeToString(b.Lookup(tenantID, purpose, id.String()))
	return token, HashToken(token)
}

// TokenTenant reads the tenant ID from a token with one in front. It only says where
// to look the token up; it proves nothing.
func TokenTenant(token string) (uuid.UUID, bool) {
	prefix, _, ok := strings.Cut(token, ".")
	if !ok || len(prefix) != 32 || len(token) > 100 {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(prefix)
	return id, err == nil && id != uuid.Nil
}

// NewCode returns a random six-digit code.
func NewCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err) // rand.Reader never fails since Go 1.24.
	}
	return fmt.Sprintf("%06d", n)
}
