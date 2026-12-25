package secrets

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// OWASP's recommended Argon2id parameters.
const (
	argonMemory  = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeySize = 32
)

// Hashing is deliberately expensive, so a burst of logins must queue and not exhaust
// memory.
var hashing = make(chan struct{}, 2*runtime.GOMAXPROCS(0))

// HashPassword returns an Argon2id hash in the usual $argon2id$ format.
func HashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt) // Never fails since Go 1.24.
	key := argon(password, salt, argonTime, argonMemory, argonThreads, argonKeySize)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

var decoy = sync.OnceValue(func() string { return HashPassword("decoy") })

// CheckPassword compares a password with a stored hash. A nil hash takes just as long,
// so response time does not reveal which accounts exist.
func CheckPassword(password string, stored *string) bool {
	hash := decoy()
	if stored != nil {
		hash = *stored
	}
	return matches(password, hash) && stored != nil
}

func matches(password, hash string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) != argonKeySize {
		return false
	}
	return subtle.ConstantTimeCompare(argon(password, salt, time, memory, threads, argonKeySize), want) == 1
}

func argon(password string, salt []byte, time, memory uint32, threads uint8, size uint32) []byte {
	hashing <- struct{}{}
	defer func() { <-hashing }()
	return argon2.IDKey([]byte(password), salt, time, memory, threads, size)
}
