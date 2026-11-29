package collector

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// diskHealthCollector collects SMART health with smartctl (smartmontools). Disabled by default.
type diskHealthCollector struct{}

func (diskHealthCollector) ID() string                     { return "diskHealth" }
func (diskHealthCollector) Kind() Kind                     { return KindMetric }
func (diskHealthCollector) DefaultEnabled() bool           { return false }
func (diskHealthCollector) DefaultInterval() time.Duration { return 6 * time.Hour }

func (diskHealthCollector) Hint() string {
	switch runtime.GOOS {
	case "linux":
		return "sudo systemctl edit valtopo-agent  # [Service] AmbientCapabilities=CAP_SYS_RAWIO and SupplementaryGroups=disk"
	case "windows":
		return `sc.exe config ValtopoAgent obj= LocalSystem  # reading SMART requires administrator rights`
	default:
		return "brew install smartmontools  # and run the agent as root"
	}
}

// smartctlOutput holds the fields used from smartctl -j output.
type smartctlOutput struct {
	Devices []struct {
		Name string `json:"name"`
		// Type is how smartctl reaches the disk (sat, nvme, megaraid,N…); RAID members share one name.
		Type string `json:"type"`
	} `json:"devices"`
	SmartStatus *struct {
		Passed bool `json:"passed"`
	} `json:"smart_status"`
	Temperature struct {
		Current int `json:"current"`
	} `json:"temperature"`
	Smartctl struct {
		Messages []struct {
			String string `json:"string"`
		} `json:"messages"`
	} `json:"smartctl"`
}

// smartctlTimeout is how long one disk may take to answer (a sleeping disk spins up first); a disk that hangs must
// not use up the time of the ones after it.
const smartctlTimeout = 12 * time.Second

// Collect always parses the output: smartctl's exit code is a bit mask and it can print valid JSON with a non-zero code.
// One disk that cannot be read (a USB bridge without SMART, a timeout) is skipped; only a denial or the end of the
// collection's own time stops the run, so a list cut short is never reported as the full set of disks.
func (diskHealthCollector) Collect(ctx context.Context, _ *Env, out *Result) error {
	smartctl, untrusted := findSmartctl()
	if smartctl == "" && untrusted != "" {
		return Denied("reason.untrustedTool", "path", untrusted)
	}
	if smartctl == "" {
		return Unsupported("reason.noSmartctl")
	}
	scan, err := runSmartctl(ctx, smartctl, "--scan", "-j")
	if err != nil {
		return err
	}
	results := []protocol.DiskHealth{}
	for _, device := range scan.Devices {
		if len(results) == 64 {
			break
		}
		name := device.Name
		if strings.Contains(device.Type, ",") {
			name += " (" + device.Type + ")"
		}
		deviceCtx, cancel := context.WithTimeout(ctx, smartctlTimeout)
		info, err := runSmartctl(deviceCtx, smartctl, healthArgs(device.Name, device.Type)...)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			var status *StatusError
			if errors.As(err, &status) {
				return err
			}
			continue
		}
		if info.SmartStatus == nil {
			continue
		}
		results = append(results, protocol.DiskHealth{Device: truncate(name, 256), Healthy: info.SmartStatus.Passed, TempC: info.Temperature.Current})
	}
	out.Sample.DiskHealth = results
	return nil
}

// healthArgs builds the smartctl arguments for one disk. The name and type come from the scan output; "--" keeps a
// name that starts with a dash from being read as an option.
func healthArgs(name, kind string) []string {
	args := []string{"-H", "-A", "-j"}
	if kind != "" {
		args = append(args, "-d", kind)
	}
	return append(args, "--", name)
}

// findSmartctl locates a trusted smartctl (see findTool); untrusted names one that was found but refused. A launchd
// service on macOS gets a minimal PATH without Homebrew's directories, so the usual locations are tried as well.
func findSmartctl() (path, untrusted string) {
	switch runtime.GOOS {
	case "windows":
		return findTool("smartctl.exe", filepath.Join(os.Getenv("ProgramFiles"), "smartmontools", "bin", "smartctl.exe"))
	case "darwin":
		return findTool("smartctl", "/opt/homebrew/sbin/smartctl", "/usr/local/sbin/smartctl")
	default:
		return findTool("smartctl", "/usr/sbin/smartctl", "/usr/local/sbin/smartctl")
	}
}

// runSmartctl runs smartctl and parses its JSON output; access denials become Denied. The exit code is ignored
// when the output is valid JSON; when it is not, the reason smartctl could not run is the error.
func runSmartctl(ctx context.Context, smartctl string, args ...string) (*smartctlOutput, error) {
	output, runErr := runTool(toolCommand(ctx, smartctl, args...))
	var parsed smartctlOutput
	if err := json.Unmarshal(output, &parsed); err != nil {
		if runErr != nil {
			return nil, permissionAware(runErr)
		}
		return nil, err
	}
	for _, message := range parsed.Smartctl.Messages {
		lower := strings.ToLower(message.String)
		if strings.Contains(lower, "permission denied") || strings.Contains(lower, "operation not permitted") {
			return nil, Denied("reason.permission", "detail", truncate(message.String, 250))
		}
	}
	return &parsed, nil
}
