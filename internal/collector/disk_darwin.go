package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
)

// apfsPhysical maps an APFS container to the physical disk that holds it. Only ioDevice uses it, under the disk
// collector's lock.
var apfsPhysical = map[string]string{}

// apfsReadAt is when diskutil was last asked. A container it does not list (a disk image, a volume that cannot be
// mapped) stays unknown until apfsRetry has passed, instead of running diskutil and plutil on every sample.
var apfsReadAt time.Time

// apfsRetry is how long an unknown container waits before diskutil is asked again.
const apfsRetry = 10 * time.Minute

// physicalDisk is the whole disk ("disk0") in a partition name such as "disk0s2".
var physicalDisk = regexp.MustCompile(`^disk\d+`)

// ioDevice names the IO counter of a mount point. macOS counts IO per physical disk ("disk0"), while an APFS volume
// lives in a synthesized container disk ("disk3"); diskutil tells which physical disk holds each container. The
// answer is kept and asked again when a container is unknown, at most every apfsRetry. The caller holds the
// collector's lock.
func (*diskCollector) ioDevice(ctx context.Context, partition disk.PartitionStat) string {
	match := apfsContainer.FindStringSubmatch(partition.Device)
	if match == nil {
		return physicalDisk.FindString(strings.TrimPrefix(partition.Device, "/dev/"))
	}
	if _, ok := apfsPhysical[match[1]]; !ok && time.Since(apfsReadAt) >= apfsRetry {
		apfsReadAt = time.Now()
		// A failed run keeps the previous answer.
		if stores := apfsStores(ctx); len(stores) > 0 {
			apfsPhysical = stores
		}
	}
	return apfsPhysical[match[1]]
}

// apfsStores reads "diskutil apfs list" (read-only) and maps every container to its physical disk. plutil, part of
// every macOS, turns the property list into JSON. Both are run from their fixed system paths, never from PATH.
func apfsStores(ctx context.Context) map[string]string {
	stores := map[string]string{}
	list, err := runTool(toolCommand(ctx, "/usr/sbin/diskutil", "apfs", "list", "-plist"))
	if err != nil {
		return stores
	}
	convert := toolCommand(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", "-")
	convert.Stdin = bytes.NewReader(list)
	output, err := runTool(convert)
	if err != nil {
		return stores
	}
	var parsed struct {
		Containers []struct {
			ContainerReference      string
			DesignatedPhysicalStore string
		}
	}
	if json.Unmarshal(output, &parsed) != nil {
		return stores
	}
	for _, container := range parsed.Containers {
		stores[container.ContainerReference] = physicalDisk.FindString(container.DesignatedPhysicalStore)
	}
	return stores
}
