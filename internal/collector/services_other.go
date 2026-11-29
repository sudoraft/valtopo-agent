//go:build !linux && !darwin && !windows

package collector

import (
	"context"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// listServices reports "not supported" on other platforms.
func listServices(context.Context) ([]protocol.Service, error) {
	return nil, Unsupported("reason.platformUnsupported")
}
