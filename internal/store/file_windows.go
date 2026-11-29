//go:build windows

package store

import "os"

// noFollow is zero on Windows: there is no O_NOFOLLOW, but os.Lstat reports symlinks and junctions as non-regular
// files, and O_EXCL (CREATE_NEW) fails on any existing entry, links included.
const noFollow = 0

// linkCount is not available from os.FileInfo on Windows; the data directory's ACL keeps other accounts out.
func linkCount(os.FileInfo) uint64 { return 1 }
