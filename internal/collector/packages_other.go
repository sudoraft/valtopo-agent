//go:build !linux && !darwin && !windows

package collector

import "context"

// listPackages reports "not supported" on other platforms.
func listPackages(context.Context) (string, []rawPackage, error) {
	return "", nil, Unsupported("reason.platformUnsupported")
}
