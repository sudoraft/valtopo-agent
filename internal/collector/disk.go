package collector

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/sudoraft/valtopo-agent/internal/paths"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// pseudoFilesystems are virtual filesystems that hold no data; they are skipped to keep the report small.
var pseudoFilesystems = map[string]bool{
	"tmpfs": true, "devtmpfs": true, "overlay": true, "squashfs": true, "proc": true, "sysfs": true, "cgroup": true,
	"cgroup2": true, "devpts": true, "mqueue": true, "debugfs": true, "tracefs": true, "securityfs": true, "pstore": true,
	"bpf": true, "autofs": true, "fusectl": true, "configfs": true, "nsfs": true, "ramfs": true, "hugetlbfs": true,
	"efivarfs": true, "binfmt_misc": true, "rpc_pipefs": true, "fuse.lxcfs": true, "devfs": true, "nullfs": true,
}

// diskCollector collects usage, inode usage and read/write throughput per mount point.
type diskCollector struct {
	mu       sync.Mutex
	previous map[string]disk.IOCountersStat
	at       time.Time
	// waiting holds the answers of mount points that did not respond in time (see usage).
	waiting map[string]chan *disk.UsageStat
}

// usageTimeout is how long one mount point may take to report its usage.
const usageTimeout = 5 * time.Second

// readUsage reads the usage of a mount point; tests replace it.
var readUsage = disk.UsageWithContext

// newDiskCollector creates the disk collector, which keeps the previous counters to compute IO rates.
func newDiskCollector() *diskCollector {
	return &diskCollector{previous: map[string]disk.IOCountersStat{}, waiting: map[string]chan *disk.UsageStat{}}
}

func (*diskCollector) ID() string                     { return "disk" }
func (*diskCollector) Kind() Kind                     { return KindMetric }
func (*diskCollector) DefaultEnabled() bool           { return true }
func (*diskCollector) DefaultInterval() time.Duration { return 60 * time.Second }
func (*diskCollector) Hint() string                   { return "" }

func (c *diskCollector) Collect(ctx context.Context, env *Env, out *Result) error {
	partitions, err := disk.PartitionsWithContext(ctx, false)
	if err != nil {
		return err
	}
	counters, _ := disk.IOCountersWithContext(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(c.at)
	chosen := representatives(partitions, env.Filters.Mounts)
	disks := []protocol.Disk{}
	for _, partition := range partitions {
		if !chosen[partition.Mountpoint] {
			continue
		}
		delete(chosen, partition.Mountpoint)
		usage := c.usage(ctx, paths.HostPath(partition.Mountpoint))
		if usage == nil || usage.Total == 0 {
			continue
		}
		item := protocol.Disk{
			Mount: truncate(partition.Mountpoint, 512), UsedPct: clampPct(usage.UsedPercent),
			InodesUsedPct: clampPct(usage.InodesUsedPercent), TotalBytes: usage.Total,
		}
		device := c.ioDevice(ctx, partition)
		if current, ok := counters[device]; ok {
			if previous, ok := c.previous[device]; ok {
				item.ReadBps = rate(previous.ReadBytes, current.ReadBytes, elapsed)
				item.WriteBps = rate(previous.WriteBytes, current.WriteBytes, elapsed)
			}
		}
		disks = append(disks, item)
		if len(disks) == 64 {
			break
		}
	}
	c.previous, c.at = counters, now
	out.Sample.Disks = disks
	return nil
}

// usage reads a mount point's usage without letting it block the collection. The system call cannot be cancelled,
// and a dead network mount or a FUSE filesystem whose daemon hangs never answers: the mount point is left out
// after usageTimeout, and it is not asked again while that call is still pending, so stuck calls do not pile up.
// It returns nil when there is no answer. The caller holds the collector's lock.
func (c *diskCollector) usage(ctx context.Context, mount string) *disk.UsageStat {
	if pending, ok := c.waiting[mount]; ok {
		select {
		case <-pending:
			delete(c.waiting, mount)
		default:
			return nil
		}
	}
	answer := make(chan *disk.UsageStat, 1)
	go func() {
		usage, err := readUsage(context.WithoutCancel(ctx), mount)
		if err != nil {
			usage = nil
		}
		answer <- usage
	}()
	timer := time.NewTimer(usageTimeout)
	defer timer.Stop()
	select {
	case usage := <-answer:
		return usage
	case <-timer.C:
	case <-ctx.Done():
	}
	c.waiting[mount] = answer
	return nil
}

// apfsContainer finds the APFS container ("disk3") in a volume device such as "/dev/disk3s1" or "/dev/disk3s3s1".
var apfsContainer = regexp.MustCompile(`^/dev/(disk\d+)s\d+`)

// spaceGroup names the pool of space a mount point draws from. Every volume of an APFS container shares the
// container's space, and a device mounted twice (bind mounts) is one disk: each pool is reported once.
func spaceGroup(partition disk.PartitionStat) string {
	if partition.Fstype == "apfs" {
		if match := apfsContainer.FindStringSubmatch(partition.Device); match != nil {
			return "apfs:" + match[1]
		}
	}
	if strings.HasPrefix(partition.Device, "/dev/") {
		return partition.Device
	}
	return "mount:" + partition.Mountpoint
}

// representatives picks one mount point per pool of space: the shortest path, so "/" stands for its whole APFS
// container and a disk wins over its bind mounts. Virtual filesystems, filtered mounts and the macOS system
// volumes under /System/Volumes (VM, Preboot, Update, xarts…) are left out.
func representatives(partitions []disk.PartitionStat, filters []string) map[string]bool {
	best := map[string]string{}
	for _, partition := range partitions {
		mount := partition.Mountpoint
		if pseudoFilesystems[partition.Fstype] || matchAny(filters, mount) ||
			(partition.Fstype == "apfs" && strings.HasPrefix(mount, "/System/Volumes/")) {
			continue
		}
		group := spaceGroup(partition)
		if current, ok := best[group]; !ok || len(mount) < len(current) || (len(mount) == len(current) && mount < current) {
			best[group] = mount
		}
	}
	chosen := make(map[string]bool, len(best))
	for _, mount := range best {
		chosen[mount] = true
	}
	return chosen
}
