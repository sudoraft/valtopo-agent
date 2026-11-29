//go:build !windows

package paths

import (
	"os"
	"os/user"
	"path/filepath"
	"testing"
)

// TestSecureDataDirSkipsLinks checks that a symlink or a hard link planted in the data directory cannot make
// SecureDataDir change a file outside it.
func TestSecureDataDirSkipsLinks(t *testing.T) {
	current, err := user.Current()
	if err != nil {
		t.Skip(err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("VALTOPO_DATA_DIR", dir)
	db := filepath.Join(dir, "agent.db")
	if err := os.WriteFile(db, []byte("db"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "planted")); err != nil {
		t.Fatal(err)
	}

	if err := SecureDataDir(current.Username); err != nil {
		t.Fatalf("SecureDataDir: %v", err)
	}
	if info, _ := os.Stat(outside); info.Mode().Perm() != 0o644 {
		t.Fatalf("the symlink target was changed: %v", info.Mode().Perm())
	}
	if info, _ := os.Stat(db); info.Mode().Perm() != 0o600 {
		t.Fatalf("the database was not secured: %v", info.Mode().Perm())
	}

	if err := os.Link(outside, filepath.Join(dir, "hardlink")); err != nil {
		t.Skip("hard links are not supported here:", err)
	}
	if err := SecureDataDir(current.Username); err == nil {
		t.Fatal("a file with several hard links must be refused")
	}
	if info, _ := os.Stat(outside); info.Mode().Perm() != 0o644 {
		t.Fatalf("the hard link target was changed: %v", info.Mode().Perm())
	}
}

// TestSecureTreeStaysInside checks that an entry reached through a directory that was swapped for a symbolic link
// (what the service account could do while root walks its data directory) is refused, not changed.
func TestSecureTreeStaysInside(t *testing.T) {
	outside := t.TempDir()
	victim := filepath.Join(outside, "shadow")
	if err := os.WriteFile(victim, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "sub")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := secureTree(root, filepath.Join("sub", "shadow"), os.Getuid(), os.Getgid()); err == nil {
		t.Fatal("an entry outside the data directory must be refused")
	}
	if info, _ := os.Stat(victim); info.Mode().Perm() != 0o644 {
		t.Fatalf("a file outside the data directory was changed: %v", info.Mode().Perm())
	}
}

// TestSecureDataDirNested checks that subdirectories and their files are secured too.
func TestSecureDataDirNested(t *testing.T) {
	current, err := user.Current()
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	t.Setenv("VALTOPO_DATA_DIR", dir)
	nested := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(nested, "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SecureDataDir(current.Username); err != nil {
		t.Fatalf("SecureDataDir: %v", err)
	}
	if info, _ := os.Stat(nested); info.Mode().Perm() != 0o700 {
		t.Fatalf("a nested directory was not secured: %v", info.Mode().Perm())
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Fatalf("a nested file was not secured: %v", info.Mode().Perm())
	}
}

// TestSecureEntryHardLinkRace checks that a hard link to a file outside the data directory, removed again right
// after it was opened (so the descriptor shows a single link), does not get the outside file changed.
func TestSecureEntryHardLinkRace(t *testing.T) {
	victim := filepath.Join(t.TempDir(), "sudoers")
	if err := os.WriteFile(victim, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	planted := filepath.Join(dir, "planted")
	if err := os.Link(victim, planted); err != nil {
		t.Skip("hard links are not supported here:", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	file, err := root.OpenFile("planted", os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := os.Remove(planted); err != nil {
		t.Fatal(err)
	}
	if secured, err := secureEntry(root, "planted", file, false, os.Getuid(), os.Getgid()); secured || err != nil {
		t.Fatalf("an entry that left the data directory must be left alone: %v %v", secured, err)
	}
	if info, _ := os.Stat(victim); info.Mode().Perm() != 0o644 {
		t.Fatalf("a file outside the data directory was changed: %v", info.Mode().Perm())
	}
}
