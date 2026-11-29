//go:build !windows

package store

import (
	"os"
	"path/filepath"
	"testing"
)

// TestOpenRefusesLinks checks that a symlink or hard link planted in place of the database (or its -wal file) is
// refused and that nothing is written to the file it points at.
func TestOpenRefusesLinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "target")

	// A dangling symlink: following it would create the target.
	db := filepath.Join(dir, "agent.db")
	if err := os.Symlink(target, db); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(db); err == nil {
		s.Close()
		t.Fatal("a symlinked database must be refused")
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("the symlink target must not be created")
	}
	os.Remove(db)

	// A hard link to another file.
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(target, db); err != nil {
		t.Skip("hard links are not supported here:", err)
	}
	if s, err := Open(db); err == nil {
		s.Close()
		t.Fatal("a hard-linked database must be refused")
	}
	os.Remove(db)

	// A symlinked -wal file next to a real database.
	if err := os.Symlink(target, db+"-wal"); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(db); err == nil {
		s.Close()
		t.Fatal("a symlinked -wal file must be refused")
	}
	if info, _ := os.Stat(target); info.Size() != 0 {
		t.Fatal("the -wal target must not be written")
	}
	os.Remove(db + "-wal")

	s, err := Open(db)
	if err != nil {
		t.Fatalf("a plain database must open: %v", err)
	}
	s.Close()
	if info, err := os.Lstat(db); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the database must be created with mode 0600: %v %v", info, err)
	}
}
