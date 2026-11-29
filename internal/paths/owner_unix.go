//go:build !windows

package paths

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/sudoraft/valtopo-agent/internal/i18n"
)

// IsAdmin reports whether the process runs as root.
func IsAdmin() bool { return os.Geteuid() == 0 }

// SecureDataDir hands the data directory over to the service account: directories 0700, files 0600.
// The database holds the private key and the password hash; only the service account and root may read it.
//
// It runs as root inside a directory the service account can write to, so it must not be tricked into changing
// a file elsewhere. The tree is walked through an os.Root, which resolves every path element below the data
// directory itself and refuses one that leads outside: a directory swapped for a symbolic link while the walk is
// under way cannot redirect it. Symlinks and other special entries are skipped, every entry is changed through its
// descriptor (no path race), and a regular file with more than one hard link is refused (it could be a link to a
// system file such as the agent binary).
func SecureDataDir(account string) error {
	owner, err := user.Lookup(account)
	if err != nil {
		return i18n.New("error.userNotFound", "user", account, "detail", err.Error())
	}
	uid, _ := strconv.Atoi(owner.Uid)
	gid, _ := strconv.Atoi(owner.Gid)
	root, err := os.OpenRoot(DataDir())
	if err != nil {
		return err
	}
	defer root.Close()
	return secureTree(root, ".", uid, gid)
}

// secureTree secures the entry called name (a path relative to the root) and, for a directory, everything below it.
// An entry that disappeared meanwhile is skipped: the running service creates and removes SQLite's -wal and -shm
// files at any time.
func secureTree(root *os.Root, name string, uid, gid int) error {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) && name != "." {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return nil
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) && name != "." {
		return nil
	}
	if err != nil {
		return err
	}
	isDir, err := secureEntry(root, name, file, info.IsDir(), uid, gid)
	var entries []os.DirEntry
	if err == nil && isDir {
		entries, err = file.ReadDir(-1)
	}
	file.Close()
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := secureTree(root, filepath.Join(name, entry.Name()), uid, gid); err != nil {
			return err
		}
	}
	return nil
}

// secureEntry sets the mode and owner of one open entry; wantDir is what the walk saw before opening it. It reports
// whether the entry is a directory that was secured.
//
// The link count of a regular file is read through its name after the file was opened. Read from the descriptor
// alone it could be raced: a hard link to a system file, removed again right after the open, leaves a descriptor
// whose file has one link, the one outside the data directory. A name that still leads to the opened file and has
// a single link proves that this single link is the one inside the data directory.
func secureEntry(root *os.Root, name string, file *os.File, wantDir bool, uid, gid int) (bool, error) {
	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	mode := os.FileMode(0o600)
	switch {
	case wantDir && info.IsDir():
		mode = 0o700
	case !wantDir && info.Mode().IsRegular():
		named, err := root.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !os.SameFile(named, info) {
			// The entry was replaced after the open: leave it alone.
			return false, nil
		}
		if stat, ok := named.Sys().(*syscall.Stat_t); ok && uint64(stat.Nlink) > 1 {
			return false, fmt.Errorf("%s has more than one hard link; refusing to change it", filepath.Join(DataDir(), name))
		}
	default:
		// The entry was replaced between the walk and the open: leave it alone.
		return false, nil
	}
	if err := file.Chmod(mode); err != nil {
		return false, err
	}
	return info.IsDir(), file.Chown(uid, gid)
}
