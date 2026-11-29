//go:build !windows

package store

import (
	"os"
	"syscall"
)

// noFollow makes an open fail when the last path element is a symbolic link.
const noFollow = syscall.O_NOFOLLOW

// linkCount returns the number of hard links of a file.
func linkCount(info os.FileInfo) uint64 {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(stat.Nlink)
	}
	return 1
}
