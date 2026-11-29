package collector

import (
	"context"
	"github.com/sudoraft/valtopo-agent/internal/i18n"
	"os"
	"runtime"
	"strings"

	"github.com/shirou/gopsutil/v4/host"
	"github.com/sudoraft/valtopo-agent/internal/paths"
)

// MachineID is the machine's persistent identity; when the same machine is reinstalled the server renews its record
// instead of creating a new agent. Linux: /etc/machine-id · Windows: MachineGuid · macOS: IOPlatformUUID.
// /proc/sys/kernel/random/boot_id is not used because it changes on every boot.
func MachineID(ctx context.Context) (string, error) {
	if runtime.GOOS == "linux" {
		for _, file := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id", "/sys/class/dmi/id/product_uuid"} {
			if data, err := os.ReadFile(paths.HostPath(file)); err == nil {
				if id := strings.TrimSpace(string(data)); len(id) >= 8 {
					return id, nil
				}
			}
		}
		return "", i18n.New("error.machineId")
	}
	id, err := host.HostIDWithContext(ctx)
	if err != nil {
		return "", err
	}
	if id = strings.TrimSpace(id); len(id) < 8 {
		return "", i18n.New("error.machineId")
	}
	return id, nil
}
