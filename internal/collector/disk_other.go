//go:build !darwin

package collector

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/sudoraft/valtopo-agent/internal/paths"
)

// ioDevice names the IO counter of a mount point. Windows counts IO per drive ("C:"). Linux counts it per kernel
// block device: LVM and other device-mapper names (/dev/mapper/vg-root) are links to the real one (dm-0).
func (*diskCollector) ioDevice(_ context.Context, partition disk.PartitionStat) string {
	if runtime.GOOS == "windows" {
		return strings.TrimSuffix(partition.Device, `\`)
	}
	// Only block devices have a counter. The source of a network or FUSE mount is free text chosen by whoever
	// mounted it, and must not be followed as a path.
	if !strings.HasPrefix(partition.Device, "/dev/") {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(paths.HostPath(partition.Device)); err == nil {
		return filepath.Base(resolved)
	}
	return filepath.Base(partition.Device)
}
