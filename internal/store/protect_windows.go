//go:build windows

package store

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// On Windows the private key is encrypted with DPAPI in machine scope. Installation runs as an administrator while
// the service runs as the "NT SERVICE\ValtopoAgent" virtual account, so user scope could not be decrypted by the
// service. Machine scope plus the restrictive ProgramData ACL protect the key, and a copied file cannot be decrypted
// on another machine.
const cryptProtectFlags = 0x1 | 0x4 // CRYPTPROTECT_UI_FORBIDDEN | CRYPTPROTECT_LOCAL_MACHINE

// errEmptyBlob is returned instead of passing an empty buffer to DPAPI (taking &data[0] of it would panic).
var errEmptyBlob = errors.New("empty key")

// protect encrypts the key with DPAPI.
func protect(key []byte) ([]byte, error) {
	if len(key) == 0 {
		return nil, errEmptyBlob
	}
	in := windows.DataBlob{Size: uint32(len(key)), Data: &key[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, cryptProtectFlags, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

// unprotect decrypts a DPAPI-protected key.
func unprotect(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errEmptyBlob
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, cryptProtectFlags, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
