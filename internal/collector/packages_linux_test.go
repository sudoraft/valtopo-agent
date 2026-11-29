package collector

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadDpkg checks that only installed packages are read and that multi-arch packages are kept apart.
func TestReadDpkg(t *testing.T) {
	file := filepath.Join(t.TempDir(), "status")
	content := "Package: nginx\nStatus: install ok installed\nArchitecture: amd64\nVersion: 1.27.3-1\n\n" +
		"Package: apache2\nStatus: deinstall ok config-files\nVersion: 2.4\n\n" +
		"Package: libc6\nStatus: install ok installed\nArchitecture: i386\nMulti-Arch: same\nVersion: 2.39\n"
	os.WriteFile(file, []byte(content), 0o600)
	items, err := readDpkg(file)
	if err != nil || len(items) != 2 || items[0].Name != "nginx" || items[1].Name != "libc6:i386" {
		t.Fatalf("unexpected result: %+v %v", items, err)
	}
}

// TestReadPackageDatabases feeds the readers malformed and oversized databases: they must return what is valid, or
// an error, and never panic.
func TestReadPackageDatabases(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}

	apk := write("installed", "P:musl\nV:1.2.5-r0\nD:"+strings.Repeat("so:libc.musl ", 20000)+"\n\nP:\nV:1\n\nV:2\n\nP\n:\n\nP:busybox\nV:1.36")
	items, err := readApk(apk)
	if err != nil || len(items) != 2 || items[0] != (rawPackage{"musl", "1.2.5-r0"}) || items[1] != (rawPackage{"busybox", "1.36"}) {
		t.Fatalf("apk: %+v %v", items, err)
	}

	write("local/zlib-1.3-1/desc", "%NAME%\nzlib\n\n%VERSION%\n1.3-1\n")
	write("local/cut-1/desc", "%NAME%")
	write("local/empty-1/desc", "")
	write("local/last-1/desc", "%VERSION%\n2\n%NAME%\n")
	write("local/ALPM_DB_VERSION", "9\n")
	items, err = readPacman(filepath.Join(dir, "local"))
	if err != nil || len(items) != 1 || items[0] != (rawPackage{"zlib", "1.3-1"}) {
		t.Fatalf("pacman: %+v %v", items, err)
	}

	dpkg := write("status", "Package\n: \nPackage: a\nStatus: install ok installed\nDescription: x\n Package: fake\n Status: no\n\n\n\nStatus: install ok installed\n\nPackage: b\nStatus: install ok not-installed")
	items, err = readDpkg(dpkg)
	if err != nil || len(items) != 1 || items[0].Name != "a" {
		t.Fatalf("dpkg: %+v %v", items, err)
	}
	if _, err = readDpkg(write("long", "Package: "+strings.Repeat("x", 2<<20)+"\n")); err == nil {
		t.Fatal("dpkg: an oversized line must be an error")
	}
}

// TestParseRpm reads rpm query output with lines that do not have the expected form.
func TestParseRpm(t *testing.T) {
	got := parseRpm("bash\t0:5.2.26-3.fc40\nkernel\t1:6.8-1\n\nwarning: database is locked\n\t\nodd\t\textra\n")
	want := []rawPackage{{"bash", "5.2.26-3.fc40"}, {"kernel", "1:6.8-1"}, {"", ""}, {"odd", "\textra"}}
	if len(got) != len(want) {
		t.Fatalf("unexpected result: %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if items := normalizePackages(got, nil); len(items) != 3 {
		t.Fatalf("entries without a name must be dropped: %v", items)
	}
}
