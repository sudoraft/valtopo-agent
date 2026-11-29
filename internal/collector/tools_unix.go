//go:build !windows

package collector

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// trustedTool refuses a binary that another user could change or swap. The file (after following symlinks) and
// every directory above it, up to the root, must belong to root or to the user the agent runs as (to root alone
// when the agent runs as root: a Homebrew binary owned by a user would otherwise let that user run code as root),
// and must not be group- or world-writable. A directory with the sticky bit (/tmp) is accepted, since only an
// entry's owner can rename or remove it there. A tool a regular user installed for an agent they run themselves
// keeps working.
func trustedTool(path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	if resolved, err = filepath.Abs(resolved); err != nil {
		return err
	}
	for entry, isFile := resolved, true; ; entry, isFile = filepath.Dir(entry), false {
		info, err := os.Lstat(entry)
		if err != nil {
			return err
		}
		if isFile != info.Mode().IsRegular() || isFile == info.IsDir() {
			return fmt.Errorf("%w: %s changed while it was checked", errUntrustedTool, entry)
		}
		if info.Mode().Perm()&0o022 != 0 && (isFile || info.Mode()&os.ModeSticky == 0) {
			return fmt.Errorf("%w: %s is writable by other users", errUntrustedTool, entry)
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || (stat.Uid != 0 && int(stat.Uid) != os.Geteuid()) {
			return fmt.Errorf("%w: %s belongs to another user", errUntrustedTool, entry)
		}
		if entry == filepath.Dir(entry) {
			return nil
		}
	}
}
