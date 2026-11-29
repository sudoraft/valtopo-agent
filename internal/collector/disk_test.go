package collector

import (
	"context"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
)

// TestRepresentatives checks that each pool of space is reported once: an APFS container by its shortest mount
// point, a bind-mounted device by its real mount, and macOS system volumes not at all.
func TestRepresentatives(t *testing.T) {
	partitions := []disk.PartitionStat{
		{Mountpoint: "/", Device: "/dev/disk3s3s1", Fstype: "apfs"},
		{Mountpoint: "/dev", Device: "devfs", Fstype: "devfs"},
		{Mountpoint: "/System/Volumes/VM", Device: "/dev/disk3s6", Fstype: "apfs"},
		{Mountpoint: "/System/Volumes/Data", Device: "/dev/disk3s1", Fstype: "apfs"},
		{Mountpoint: "/System/Volumes/xarts", Device: "/dev/disk1s2", Fstype: "apfs"},
		{Mountpoint: "/Volumes/Recovery", Device: "/dev/disk3s5", Fstype: "apfs"},
		{Mountpoint: "/Volumes/Backup", Device: "/dev/disk5s1", Fstype: "apfs"},
		{Mountpoint: "/srv/data/bind", Device: "/dev/sdb1", Fstype: "ext4"},
		{Mountpoint: "/srv/data", Device: "/dev/sdb1", Fstype: "ext4"},
		{Mountpoint: "/mnt/nfs", Device: "server:/export", Fstype: "nfs4"},
		{Mountpoint: "/mnt/private", Device: "/dev/sdc1", Fstype: "ext4"},
	}
	got := representatives(partitions, []string{"/mnt/private"})
	want := []string{"/", "/Volumes/Backup", "/srv/data", "/mnt/nfs"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, mount := range want {
		if !got[mount] {
			t.Fatalf("%s is missing from %v", mount, got)
		}
	}
}

// TestUsageDoesNotBlock checks that a mount point that never answers (a dead NFS server) is left out instead of
// blocking the collection, and that it is not asked again while the first call is still stuck.
func TestUsageDoesNotBlock(t *testing.T) {
	release := make(chan struct{})
	calls := make(chan string, 8)
	original := readUsage
	readUsage = func(_ context.Context, mount string) (*disk.UsageStat, error) {
		calls <- mount
		if mount == "/stuck" {
			<-release
		}
		return &disk.UsageStat{Total: 1}, nil
	}
	defer func() { readUsage = original }()

	collector := newDiskCollector()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if collector.usage(ctx, "/") == nil {
		t.Fatal("a healthy mount point must be read")
	}
	started := time.Now()
	if collector.usage(ctx, "/stuck") != nil || collector.usage(context.Background(), "/stuck") != nil {
		t.Fatal("a mount point that does not answer must be left out")
	}
	if time.Since(started) > 2*time.Second {
		t.Fatal("a stuck mount point blocked the collection")
	}
	if len(calls) != 2 {
		t.Fatalf("a stuck mount point was asked again: %d calls", len(calls))
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for collector.usage(context.Background(), "/stuck") == nil {
		if time.Now().After(deadline) {
			t.Fatal("a mount point that answers again must be read again")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
