// Package auth generates the local UI administrator password and hashes it with argon2id.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"golang.org/x/crypto/argon2"
)

// passwordAlphabet leaves out look-alike characters (0/O, 1/l/I) so the password can be read off a screen and typed.
const passwordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// argon2id parameters (above the OWASP recommendation, still fast enough for a single-user local UI).
const (
	argonTime    = 3
	argonMemory  = 64 * 1024
	argonThreads = 2
	argonKeyLen  = 32
	saltLen      = 16
)

// Limits a stored hash must stay within before it is computed. HashPassword writes values far inside them; a
// damaged or tampered record must neither crash the process (argon2 panics on zero rounds or threads), exhaust its
// memory, nor verify against an empty key.
const (
	maxArgonTime   = 16
	maxArgonMemory = 1024 * 1024
	minSaltLen     = 8
	minKeyLen      = 16
	maxKeyLen      = 128
)

// MinPasswordLength is the shortest password an administrator may set.
const MinPasswordLength = 12

// GeneratePassword returns a random 16-character password (≈93 bits) formatted like "9hK2-vQ7m-Lp4x-Tz8r".
func GeneratePassword() (string, error) {
	max := big.NewInt(int64(len(passwordAlphabet)))
	groups := make([]string, 4)
	for g := range groups {
		var builder strings.Builder
		for i := 0; i < 4; i++ {
			index, err := rand.Int(rand.Reader, max)
			if err != nil {
				return "", err
			}
			builder.WriteByte(passwordAlphabet[index.Int64()])
		}
		groups[g] = builder.String()
	}
	return strings.Join(groups, "-"), nil
}

// HashPassword hashes the password with argon2id in PHC string format.
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword compares a password with a hash in constant time.
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("unrecognized password hash format")
	}
	var version int
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("unsupported argon2 version")
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	if time < 1 || time > maxArgonTime || memory < 8 || memory > maxArgonMemory || threads < 1 ||
		len(salt) < minSaltLen || len(expected) < minKeyLen || len(expected) > maxKeyLen {
		return false, errors.New("password hash parameters out of range")
	}
	actual := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}
