package collector

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// listPackages merges two sources on macOS: Homebrew Cellar directories (the "brew" command refuses to run as root,
// so the directories are read) and pkgutil receipts. Names do not clash: receipts look like "com.vendor.pkg".
func listPackages(ctx context.Context) (string, []rawPackage, error) {
	items := []rawPackage{}
	for _, cellar := range []string{"/opt/homebrew/Cellar", "/usr/local/Cellar"} {
		formulas, err := os.ReadDir(cellar)
		if err != nil {
			continue
		}
		for _, formula := range formulas {
			// The Cellar belongs to a regular user: a link there must not make the agent list another directory.
			if !formula.IsDir() {
				continue
			}
			versions, err := os.ReadDir(filepath.Join(cellar, formula.Name()))
			if err != nil {
				continue
			}
			for _, version := range versions {
				if version.IsDir() {
					items = append(items, rawPackage{Name: formula.Name(), Version: version.Name()})
				}
			}
		}
	}
	if output, err := runTool(toolCommand(ctx, pkgutilPath, "--pkgs")); err == nil {
		for _, id := range strings.Fields(string(output)) {
			items = append(items, rawPackage{Name: id, Version: receiptVersion(ctx, id)})
		}
	}
	// A list cut short by the time limit would report the remaining receipts without a version.
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if len(items) == 0 {
		return "", nil, Unsupported("reason.noPackagesDarwin")
	}
	return "macos", items, nil
}

// pkgutilPath is part of macOS (system volume, protected by SIP); it is never looked up in PATH.
const pkgutilPath = "/usr/sbin/pkgutil"

// receiptVersion asks pkgutil for a receipt's version. Receipts are binary property lists, and many live outside
// /var/db/receipts, so they are not read directly.
func receiptVersion(ctx context.Context, id string) string {
	output, err := runTool(toolCommand(ctx, pkgutilPath, "--pkg-info", id))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(output), "\n") {
		if version, ok := strings.CutPrefix(line, "version: "); ok {
			return strings.TrimSpace(version)
		}
	}
	return ""
}
