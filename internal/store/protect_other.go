//go:build !windows

package store

// On Linux and macOS the private key is stored as is: the database file is mode 0600 and owned by the agent user
// (directory 0700). Root can read everything anyway, so extra encryption would add no real protection.

// protect converts the key into its stored form.
func protect(key []byte) ([]byte, error) { return append([]byte(nil), key...), nil }

// unprotect converts the stored form back into the key.
func unprotect(data []byte) ([]byte, error) { return append([]byte(nil), data...), nil }
