//go:build windows

package collector

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// trustedTool accepts a binary only below the Windows directory or Program Files, where only administrators can
// write by default. A tool found through a PATH entry elsewhere (a user-writable folder) is refused, since the
// agent may run as LocalSystem.
func trustedTool(path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	if resolved, err = filepath.Abs(resolved); err != nil {
		return err
	}
	for _, root := range trustedRoots() {
		if relative, err := filepath.Rel(root, resolved); err == nil && relative != "." && !strings.HasPrefix(relative, "..") && !filepath.IsAbs(relative) {
			return nil
		}
	}
	return fmt.Errorf("%w: %s is outside the Windows and Program Files directories", errUntrustedTool, resolved)
}

// trustedRoots are the administrator-only directories trustedTool accepts.
func trustedRoots() []string {
	roots := []string{}
	for _, variable := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		if value := os.Getenv(variable); value != "" {
			roots = append(roots, filepath.Clean(value))
		}
	}
	if len(roots) == 0 {
		roots = []string{`C:\Windows`, `C:\Program Files`, `C:\Program Files (x86)`}
	}
	return roots
}
