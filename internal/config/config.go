// Package config reads the agent's configuration file (config.yaml next to the database, or VALTOPO_CONFIG).
//
// The file holds the settings that decide how the agent is exposed on the network: the address and port of the local
// UI, the IP addresses allowed to reach it from other machines, its TLS certificate, session lifetimes and the log
// level. They live in a file on purpose and not in the database: only someone with administrator rights on the machine
// can change who may reach the UI, never a browser session. Collectors and privacy filters stay in the database and are
// edited from the UI.
//
// A missing file means the defaults (UI on 127.0.0.1:7878, this machine only). Unknown keys are rejected so a typo
// cannot silently fall back to a default. Changes take effect when the service restarts. The UI address (host, port,
// allowed IPs) can also be given to "run" as flags or environment variables, which win over the file (see Override);
// that is how a container is configured without a file of its own.
package config

import (
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/sudoraft/valtopo-agent/internal/i18n"
)

// Defaults of the local UI.
const (
	DefaultHost            = "127.0.0.1"
	DefaultPort            = 7878
	DefaultSessionIdle     = 30 * time.Minute
	DefaultSessionLifetime = 12 * time.Hour
	maxAllowedIPs          = 100
)

// Config is the content of config.yaml.
type Config struct {
	UI         UI         `yaml:"ui"`
	Monitoring Monitoring `yaml:"monitoring"`
	Log        Log        `yaml:"log"`
}

// Monitoring holds the usage thresholds that turn into events on the local Events page (0 turns one off).
type Monitoring struct {
	CPUPct    float64 `yaml:"cpu_pct"`
	MemoryPct float64 `yaml:"memory_pct"`
	DiskPct   float64 `yaml:"disk_pct"`
}

// UI configures the local web UI.
type UI struct {
	// Enabled turns the local UI off entirely when false; the agent keeps collecting (and sending, if connected).
	Enabled bool `yaml:"enabled"`
	// Host is the address to listen on: 127.0.0.1 (this machine only), 0.0.0.0 / :: (every interface) or one of the
	// machine's own addresses.
	Host string `yaml:"host"`
	// Port is the TCP port of the UI.
	Port int `yaml:"port"`
	// AllowedIPs are the addresses (single IPs or CIDR ranges) allowed to reach the UI from other machines. This
	// machine (loopback) is always allowed. Empty means nobody else, even when Host listens on every interface.
	AllowedIPs []string `yaml:"allowed_ips"`
	// TLS names an optional certificate; without it a self-signed one is generated when Host is not loopback.
	TLS TLS `yaml:"tls"`
	// SessionIdle signs a browser out after this much inactivity; SessionLifetime is the hard limit of a session.
	SessionIdle     time.Duration `yaml:"session_idle"`
	SessionLifetime time.Duration `yaml:"session_lifetime"`

	allowed []netip.Prefix
}

// TLS points at a PEM certificate and key file.
type TLS struct {
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
}

// Log configures the agent log.
type Log struct {
	// Level is debug, info, warn or error.
	Level string `yaml:"level"`
}

// Default returns the configuration used when there is no file.
func Default() *Config {
	return &Config{
		UI: UI{
			Enabled: true, Host: DefaultHost, Port: DefaultPort,
			SessionIdle: DefaultSessionIdle, SessionLifetime: DefaultSessionLifetime,
		},
		Monitoring: Monitoring{CPUPct: 90, MemoryPct: 90, DiskPct: 90},
		Log:        Log{Level: "info"},
	}
}

// Load reads and validates the file at path. A missing file returns the defaults. Keys left out of the file keep their
// default values.
func Load(path string) (*Config, error) {
	cfg := Default()
	data, err := readFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return nil, i18n.New("config.read", "path", path, "detail", err.Error())
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		return nil, i18n.New("config.parse", "path", path, "detail", err.Error())
	}
	if err := cfg.validate(); err != nil {
		return nil, withSource(err, path)
	}
	return cfg, nil
}

// Override replaces the local UI address of the file with values given to the process itself, on the command line or
// in its environment, and checks the result like the file. An empty value keeps the file's setting; allowedIPs is a
// comma-separated list that replaces the file's list. source names where the values came from in error messages.
//
// Whoever starts the process can already edit the file, so this hands nobody new control over who reaches the UI.
func (c *Config) Override(host, port, allowedIPs, source string) error {
	if host = strings.TrimSpace(host); host != "" {
		c.UI.Host = host
	}
	if port = strings.TrimSpace(port); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil {
			return withSource(i18n.New("config.badPort", "value", port), source)
		}
		c.UI.Port = number
	}
	if strings.TrimSpace(allowedIPs) != "" {
		c.UI.AllowedIPs = nil
		for _, entry := range strings.Split(allowedIPs, ",") {
			if entry = strings.TrimSpace(entry); entry != "" {
				c.UI.AllowedIPs = append(c.UI.AllowedIPs, entry)
			}
		}
	}
	if err := c.validate(); err != nil {
		return withSource(err, source)
	}
	return nil
}

// withSource fills the "{path}:" every validation message starts with, so the reader sees where the bad value is.
func withSource(err error, source string) error {
	message := i18n.Wrap(err, "config.parse")
	if message.Args == nil {
		message.Args = map[string]string{}
	}
	message.Args["path"] = source
	return message
}

// maxFileBytes is the largest config.yaml that is read; the commented template is under 2 KB.
const maxFileBytes = 1 << 20

// readFile reads the configuration file. Administrator commands read it as root from a directory the service
// account owns, so anything that is not a regular file of a sane size is refused before it is opened: a named pipe
// would block the command forever, a device or a huge file would exhaust its memory.
func readFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileBytes {
		return nil, errors.New("the file is larger than 1 MiB")
	}
	return data, nil
}

// validate checks every value and prepares the allowed IP list.
func (c *Config) validate() error {
	host := strings.TrimSpace(c.UI.Host)
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if host == "" {
		host = DefaultHost
	}
	if host != "localhost" && net.ParseIP(host) == nil {
		return i18n.New("config.badHost", "value", c.UI.Host)
	}
	c.UI.Host = host
	if c.UI.Port < 1 || c.UI.Port > 65535 {
		return i18n.New("config.badPort", "value", strconv.Itoa(c.UI.Port))
	}
	if len(c.UI.AllowedIPs) > maxAllowedIPs {
		return i18n.New("config.tooManyIPs", "max", strconv.Itoa(maxAllowedIPs))
	}
	c.UI.allowed = nil
	for _, entry := range c.UI.AllowedIPs {
		prefix, err := ParsePrefix(entry)
		if err != nil {
			return i18n.New("config.badIP", "value", entry)
		}
		c.UI.allowed = append(c.UI.allowed, prefix)
	}
	if (c.UI.TLS.CertFile == "") != (c.UI.TLS.KeyFile == "") {
		return i18n.New("config.tlsPair")
	}
	// The pair is loaded here too, so "valtopo-agent config" reports a bad file instead of a UI that never starts.
	if c.UI.TLS.CertFile != "" {
		if _, err := tls.LoadX509KeyPair(c.UI.TLS.CertFile, c.UI.TLS.KeyFile); err != nil {
			return i18n.New("config.badTLS", "detail", err.Error())
		}
	}
	if c.UI.SessionIdle < time.Minute || c.UI.SessionLifetime < c.UI.SessionIdle {
		return i18n.New("config.badSession")
	}
	for _, value := range []float64{c.Monitoring.CPUPct, c.Monitoring.MemoryPct, c.Monitoring.DiskPct} {
		if value < 0 || value > 100 {
			return i18n.New("config.badThreshold", "value", strconv.FormatFloat(value, 'f', -1, 64))
		}
	}
	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		return i18n.New("config.badLevel", "value", c.Log.Level)
	}
	return nil
}

// ParsePrefix turns "203.0.113.10", "10.0.0.0/24" or "2001:db8::/32" into a prefix; a single address becomes /32 or
// /128.
func ParsePrefix(value string) (netip.Prefix, error) {
	value = strings.TrimSpace(value)
	if strings.Contains(value, "/") {
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return netip.Prefix{}, err
		}
		return prefix.Masked(), nil
	}
	addr, err := netip.ParseAddr(value)
	if err != nil {
		return netip.Prefix{}, err
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

// Address is host:port for net.Listen.
func (u UI) Address() string { return net.JoinHostPort(u.Host, strconv.Itoa(u.Port)) }

// Local reports whether the UI listens on loopback only (reachable from this machine alone).
func (u UI) Local() bool { return IsLoopback(u.Host) }

// Allows reports whether a client address may reach the UI: this machine always, others only when listed.
func (u UI) Allows(addr netip.Addr) bool {
	addr = addr.Unmap()
	if addr.IsLoopback() {
		return true
	}
	for _, prefix := range u.allowed {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// IsLoopback reports whether host can only be reached from this machine.
func IsLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// WriteDefault writes the commented default file when path does not exist yet. It never overwrites an existing file.
func WriteDefault(path string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := file.WriteString(Template); err != nil {
		file.Close()
		return false, err
	}
	return true, file.Close()
}

// Template is the file written at installation. Every value in it is the default.
const Template = `# Valtopo agent configuration.
#
# Only administrators of this machine can edit this file; the local UI shows these values read-only.
# Restart the service after a change:
#   Linux:   sudo systemctl restart valtopo-agent
#   macOS:   sudo launchctl kickstart -k system/com.valtopo.agent
#   Windows: Restart-Service ValtopoAgent
#   Docker:  docker restart valtopo-agent
# Check the file before restarting: valtopo-agent config

ui:
  # Turn the local web UI off entirely (the agent keeps collecting and sending).
  enabled: true

  # Address the UI listens on.
  #   127.0.0.1   this machine only (default; use an SSH tunnel for remote access)
  #   0.0.0.0     every IPv4 interface      ::   every interface (IPv4 and IPv6)
  #   10.0.0.5    one of this machine's own addresses
  # Any address other than loopback serves the UI over HTTPS only.
  host: 127.0.0.1

  # TCP port of the UI. Ports below 1024 need extra privileges; keep it above.
  port: 7878

  # Who may open the UI from other machines: single addresses or CIDR ranges. This machine is always allowed.
  # Empty = nobody else, even when host is 0.0.0.0. Connections from other addresses are closed before TLS.
  # 0.0.0.0/0 and ::/0 allow every address (not recommended).
  allowed_ips: []
  #   - 192.168.1.20
  #   - 10.0.0.0/24
  #   - 2001:db8::/48

  # Your own certificate (PEM) for HTTPS. Left empty, a self-signed certificate is generated once and kept.
  tls:
    cert_file: ""
    key_file: ""

  # A browser session ends after this much inactivity, and in any case after session_lifetime.
  session_idle: 30m
  session_lifetime: 12h

monitoring:
  # Usage percentages that are written to the Events page of the local UI: CPU and memory when they stay above the
  # value for 90 seconds, a disk as soon as a mount point is fuller. 0 turns one off.
  cpu_pct: 90
  memory_pct: 90
  disk_pct: 90

log:
  # debug, info, warn or error. Logs are always in English.
  level: info
`
