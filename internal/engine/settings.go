package engine

import (
	"context"
	"strings"

	"github.com/sudoraft/valtopo-agent/internal/collector"
	"github.com/sudoraft/valtopo-agent/internal/store"
)

// Setting keys (settings table). The local UI and the CLI use the same keys.
const (
	KeyPrivacyMounts     = "privacy.mounts"
	KeyPrivacyInterfaces = "privacy.interfaces"
	KeyPrivacyPackages   = "privacy.packages"
	// KeyDisplayName is the panel name the machine's administrator suggests (sent with enrollment and inventory).
	KeyDisplayName = "agent.displayName"
	KeyTLSCert     = "ui.tls.cert"
	KeyTLSKey      = "ui.tls.key"

	keyPaused          = "connection.paused"
	keyDelivery        = "stats.delivery"
	keyLastRequestAt   = "state.lastRequestAt"
	keyLastSuccessAt   = "state.lastSuccessAt"
	keyLastError       = "state.lastError"
	keyLastErrorAt     = "state.lastErrorAt"
	keyEnvironmentName = "state.environmentName"
	keyHost            = "inventory.host"
	keyPackages        = "inventory.packages"
	keyPending         = "inventory.pending"
	keyFullPackages    = "inventory.full"
)

// LoadFilters reads the privacy settings (one glob per line).
func LoadFilters(ctx context.Context, st *store.Store) collector.Filters {
	return collector.Filters{
		Mounts:     SplitLines(st.Setting(ctx, KeyPrivacyMounts, "")),
		Interfaces: SplitLines(st.Setting(ctx, KeyPrivacyInterfaces, "")),
		Packages:   SplitLines(st.Setting(ctx, KeyPrivacyPackages, "")),
	}
}

// SplitLines turns multi-line text into trimmed, non-empty lines (at most 200).
func SplitLines(value string) []string {
	lines := []string{}
	for _, line := range strings.Split(value, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" && len(lines) < 200 {
			lines = append(lines, trimmed)
		}
	}
	return lines
}
