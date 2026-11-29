// Package service registers the agent with the operating system's service manager: systemd on Linux, the Service
// Control Manager on Windows and launchd on macOS (kardianos/service).
package service

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/kardianos/service"
	"github.com/sudoraft/valtopo-agent/internal/i18n"
)

// Name is the service name in the operating system.
func Name() string {
	switch runtime.GOOS {
	case "windows":
		return "ValtopoAgent"
	case "darwin":
		return "com.valtopo.agent"
	default:
		return "valtopo-agent"
	}
}

// DefaultUser is the unprivileged account the service runs as.
// The install script creates this system user on Linux/macOS; on Windows the virtual service account comes into
// existence with the service.
func DefaultUser() string {
	switch runtime.GOOS {
	case "windows":
		return `NT SERVICE\ValtopoAgent`
	case "darwin":
		return "_valtopo"
	default:
		return "valtopo-agent"
	}
}

// systemdUnit is the hardened systemd unit. The agent sees the filesystem read-only and writes only to its data
// directory. Extra privileges (processes, SMART) can only come from CapabilityBoundingSet, granted by the
// administrator with "systemctl edit" and AmbientCapabilities. packaging/systemd/valtopo-agent.service matches it
// (service_test.go checks that).
//
// MemoryDenyWriteExecute is safe: the agent is pure Go (CGO_ENABLED=0, modernc SQLite) and nothing it runs (smartctl,
// rpm, systemctl) generates code at runtime. Left out on purpose, because they break collectors:
//   - PrivateDevices / DevicePolicy=closed: hide the disk devices and drop CAP_SYS_RAWIO, so SMART (smartctl) stops
//     working even when the administrator grants it.
//   - ProtectProc=invisible: hides PID 1 (the disk collector reads the host's mount table from /proc/1/mountinfo;
//     the fallback, /proc/self/mountinfo, is the sandbox's own namespace) and every other user's processes.
const systemdUnit = `[Unit]
Description={{Description}}
Documentation=https://github.com/sudoraft/valtopo-agent
Wants=network-online.target
After=network-online.target
ConditionFileIsExecutable={{Path | cmdEscape}}

[Service]
ExecStart={{Path | cmdEscape}}{{range Arguments}} {{. | cmd}}{{end}}
{{if UserName}}User={{UserName}}
Group={{UserName}}
{{end}}Restart=on-failure
RestartSec=10
UMask=0077
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=read-only
ReadWritePaths=/var/lib/valtopo-agent
PrivateTmp=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
ProtectClock=yes
ProtectHostname=yes
RestrictSUIDSGID=yes
RestrictRealtime=yes
RestrictNamespaces=yes
LockPersonality=yes
SystemCallArchitectures=native
SystemCallFilter=@system-service
SystemCallErrorNumber=EPERM
MemoryDenyWriteExecute=yes
ProtectKernelLogs=yes
RemoveIPC=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK
MemoryMax=512M
LimitNOFILE=8192
CapabilityBoundingSet=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH CAP_SYS_RAWIO
AmbientCapabilities=

[Install]
WantedBy=multi-user.target
`

// Config is the service definition; the service runs "valtopo-agent run".
func Config(user string) *service.Config {
	config := &service.Config{
		Name:        Name(),
		DisplayName: "Valtopo Agent",
		Description: "Valtopo monitoring agent (open source, outbound-only)",
		Arguments:   []string{"run"},
		UserName:    user,
		Option:      service.KeyValue{},
	}
	switch runtime.GOOS {
	case "linux":
		config.Option["SystemdScript"] = systemdUnit
	case "windows":
		config.Option["OnFailure"] = "restart"
		config.Option["OnFailureDelayDuration"] = "10s"
		config.Option["DelayedAutoStart"] = true
	case "darwin":
		config.Option["KeepAlive"] = true
		config.Option["RunAtLoad"] = true
	}
	return config
}

// program is the work the service manager starts and stops.
type program struct {
	run    func(context.Context) error
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

// Start runs the work in the background (the service manager does not wait). If the work fails on its own (the
// database cannot be opened, for example), the process exits with an error: otherwise it would keep waiting for a
// stop signal, doing nothing, and systemd, launchd, Windows or Docker would never restart it.
func (p *program) Start(service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.done = cancel, make(chan struct{})
	go func() {
		defer close(p.done)
		p.err = p.run(ctx)
		if p.err != nil && ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, "valtopo-agent:", p.err)
			os.Exit(1)
		}
	}()
	return nil
}

// Stop cancels the work and waits up to 15 seconds for it to finish.
func (p *program) Stop(service.Service) error {
	if p.cancel == nil {
		return nil
	}
	p.cancel()
	select {
	case <-p.done:
	case <-time.After(15 * time.Second):
		return i18n.New("error.stopTimeout")
	}
	return nil
}

// Run runs the agent as a service (or in the foreground, e.g. in Docker) until it is told to stop.
func Run(user string, run func(context.Context) error) error {
	p := &program{run: run}
	svc, err := service.New(p, Config(user))
	if err != nil {
		return err
	}
	if err := svc.Run(); err != nil {
		return err
	}
	return p.err
}

// Handle returns access to the service manager (install, start, stop, uninstall).
func Handle(user string) (service.Service, error) {
	return service.New(&program{}, Config(user))
}

// Reinstall stops and removes an existing service, then installs it again. Starting is a separate step, so the
// data directory permissions can be set first.
func Reinstall(user string) (service.Service, error) {
	svc, err := Handle(user)
	if err != nil {
		return nil, err
	}
	if _, err := svc.Status(); err == nil {
		_ = svc.Stop()
		_ = svc.Uninstall()
	}
	return svc, svc.Install()
}
