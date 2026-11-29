//go:build !windows

package collector

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestTrustedTool checks that a helper binary others can write to is refused, also through a symlink.
func TestTrustedTool(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(dir, "good")
	bad := filepath.Join(dir, "bad")
	for path, mode := range map[string]os.FileMode{good: 0o755, bad: 0o777} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(bad, link); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 {
		if err := trustedTool(good); err != nil {
			t.Fatalf("a binary only its owner can write must be accepted without root: %v", err)
		}
	}
	for _, path := range []string{bad, link} {
		if trustedTool(path) == nil {
			t.Errorf("%s is writable by everyone and must be refused", path)
		}
	}
	if path, untrusted := findTool("valtopo-no-such-tool", bad); path != "" || untrusted != bad {
		t.Fatalf("findTool must report the refused binary: %q %q", path, untrusted)
	}
}

// TestTrustedToolChecksEveryDirectory checks that a binary is refused when a directory further up can be written
// by other users (they could swap the whole directory below it), while a sticky directory such as /tmp is fine.
func TestTrustedToolChecksEveryDirectory(t *testing.T) {
	top := t.TempDir()
	inner := filepath.Join(top, "sbin")
	if err := os.Mkdir(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	tool := filepath.Join(inner, "tool")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		mode    os.FileMode
		trusted bool
	}{{0o755, true}, {0o775, false}, {0o777, false}, {0o777 | os.ModeSticky, true}}
	for _, item := range cases {
		if err := os.Chmod(top, item.mode); err != nil {
			t.Fatal(err)
		}
		err := trustedTool(tool)
		if item.trusted && err != nil {
			t.Errorf("mode %v above the tool must be accepted: %v", item.mode, err)
		}
		if !item.trusted && !errors.Is(err, errUntrustedTool) {
			t.Errorf("mode %v above the tool must be refused: %v", item.mode, err)
		}
	}
	if err := os.Chmod(top, 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestFindToolResolvesLinks checks that the path handed out for running is the checked file itself, not a link
// that could be pointed at another program after the check, and that relative paths are never used.
func TestFindToolResolvesLinks(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.WriteFile(real, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	if path, untrusted := findTool("valtopo-no-such-tool", link); path != want || untrusted != "" {
		t.Fatalf("findTool(%s) = %q %q, want %q", link, path, untrusted, want)
	}
	t.Chdir(dir)
	if path, untrusted := findTool("valtopo-no-such-tool", "real"); path != "" || untrusted != "" {
		t.Fatalf("a relative path must be ignored: %q %q", path, untrusted)
	}
}

// TestRunTool checks what a helper program gets and how much of its output is taken: no VALTOPO_* variable
// (the enrollment token), standard error in the exit error, a bounded amount of output, and no waiting for a
// child that the helper left behind with the output pipe open.
func TestRunTool(t *testing.T) {
	t.Setenv("VALTOPO_TOKEN_SECRET", "vt_sec_test")
	t.Setenv("KEPT_VARIABLE", "kept")
	shell := func(script string) *exec.Cmd { return toolCommand(context.Background(), "/bin/sh", "-c", script) }

	output, err := runTool(shell("env"))
	if err != nil || strings.Contains(string(output), "VALTOPO_") || !strings.Contains(string(output), "KEPT_VARIABLE=kept") {
		t.Fatalf("unexpected environment: %v\n%s", err, output)
	}

	output, err = runTool(shell("echo out; echo problem >&2; exit 3"))
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || string(output) != "out\n" || string(exitErr.Stderr) != "problem\n" {
		t.Fatalf("unexpected result: %q %v", output, err)
	}

	started := time.Now()
	if _, err = runTool(shell("while :; do echo 0123456789012345678901234567890123456789012345678901234567890123; done")); !errors.Is(err, errToolOutput) {
		t.Fatalf("endless output must be an error: %v", err)
	}
	if _, err = runTool(shell("sleep 30 & echo done")); err == nil || time.Since(started) > 20*time.Second {
		t.Fatalf("a child holding the pipe open must not block: %v after %s", err, time.Since(started))
	}
}
