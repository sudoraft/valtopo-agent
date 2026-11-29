package auth

import (
	"regexp"
	"strings"
	"testing"
)

// TestPasswordRoundTrip checks the generated password format and hash verification.
func TestPasswordRoundTrip(t *testing.T) {
	password, err := GeneratePassword()
	if err != nil || !regexp.MustCompile(`^[A-Za-z2-9]{4}(-[A-Za-z2-9]{4}){3}$`).MatchString(password) {
		t.Fatalf("wrong password format: %q %v", password, err)
	}
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := VerifyPassword(password, hash); !ok || err != nil {
		t.Fatalf("correct password rejected: %v", err)
	}
	if ok, _ := VerifyPassword(password+"x", hash); ok {
		t.Fatal("wrong password accepted")
	}
}

// TestVerifyRejectsUnsafeHashes checks that a damaged or tampered hash record is refused before argon2 runs: zero
// rounds or threads would panic, a huge memory cost would exhaust the machine, and an empty key would match any
// password.
func TestVerifyRejectsUnsafeHashes(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(hash, "$")
	with := func(index int, value string) string {
		changed := append([]string{}, parts...)
		changed[index] = value
		return strings.Join(changed, "$")
	}
	for name, encoded := range map[string]string{
		"zero rounds":   with(3, "m=65536,t=0,p=2"),
		"zero threads":  with(3, "m=65536,t=3,p=0"),
		"huge memory":   with(3, "m=4294967295,t=3,p=2"),
		"huge rounds":   with(3, "m=65536,t=4294967295,p=2"),
		"empty key":     with(5, ""),
		"short key":     with(5, "AAAA"),
		"empty salt":    with(4, ""),
		"wrong variant": with(1, "argon2i"),
		"truncated":     strings.Join(parts[:5], "$"),
		"empty":         "",
	} {
		ok, err := VerifyPassword("correct horse battery", encoded)
		if ok || err == nil {
			t.Errorf("%s: got ok=%t err=%v, want a refusal", name, ok, err)
		}
	}
}
