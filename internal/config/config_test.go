package config

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/i18n"
)

// write puts content into a temporary config.yaml and returns its path.
func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestMissingFileUsesDefaults checks that no file means loopback on 7878.
func TestMissingFileUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.Address() != "127.0.0.1:7878" || !cfg.UI.Local() || !cfg.UI.Enabled || cfg.Log.Level != "info" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.UI.Allows(netip.MustParseAddr("192.168.1.20")) {
		t.Fatal("no other machine may connect by default")
	}
}

// TestTemplateIsValid makes sure the file written at installation loads and equals the defaults.
func TestTemplateIsValid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.yaml")
	created, err := WriteDefault(path)
	if err != nil || !created {
		t.Fatalf("WriteDefault: %v %v", created, err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Default()
	if cfg.UI.Address() != want.UI.Address() || cfg.UI.SessionIdle != want.UI.SessionIdle ||
		cfg.UI.SessionLifetime != want.UI.SessionLifetime || cfg.Log.Level != want.Log.Level || len(cfg.UI.AllowedIPs) != 0 ||
		cfg.Monitoring != want.Monitoring {
		t.Fatalf("template differs from defaults: %+v", cfg.UI)
	}
	// An existing file is never overwritten.
	os.WriteFile(path, []byte("ui:\n  port: 9000\n"), 0o600)
	if created, _ := WriteDefault(path); created {
		t.Fatal("WriteDefault overwrote an existing file")
	}
}

// TestRemoteAccess checks host, port and the allowed list.
func TestRemoteAccess(t *testing.T) {
	cfg, err := Load(write(t, `
ui:
  host: 0.0.0.0
  port: 9443
  allowed_ips: [192.168.1.20, 10.0.0.0/24, "2001:db8::/48"]
  session_idle: 10m
log:
  level: debug
`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.Address() != "0.0.0.0:9443" || cfg.UI.Local() || cfg.UI.SessionIdle != 10*time.Minute || cfg.Log.Level != "debug" {
		t.Fatalf("unexpected config: %+v", cfg.UI)
	}
	cases := map[string]bool{
		"192.168.1.20": true, "192.168.1.21": false, "10.0.0.77": true, "10.0.1.1": false,
		"2001:db8::1": true, "2001:db9::1": false, "127.0.0.1": true, "::1": true,
		"::ffff:10.0.0.5": true, // IPv4 client on a dual-stack (::) listener
	}
	for ip, want := range cases {
		if got := cfg.UI.Allows(netip.MustParseAddr(ip)); got != want {
			t.Errorf("Allows(%s) = %v, want %v", ip, got, want)
		}
	}
}

// TestInvalid checks that every bad value is rejected with its own message and names the file.
func TestInvalid(t *testing.T) {
	cases := map[string]string{
		"ui:\n  host: example.com\n":                        "config.badHost",
		"ui:\n  port: 70000\n":                              "config.badPort",
		"ui:\n  allowed_ips: [10.0.0.300]\n":                "config.badIP",
		"ui:\n  tls:\n    cert_file: /tmp/cert.pem\n":       "config.tlsPair",
		"ui:\n  session_idle: 10s\n":                        "config.badSession",
		"ui:\n  session_idle: 2h\n  session_lifetime: 1h\n": "config.badSession",
		"log:\n  level: verbose\n":                          "config.badLevel",
		"monitoring:\n  disk_pct: 120\n":                    "config.badThreshold",
		"ui:\n  prot: 7879\n":                               "config.parse", // typo: unknown key
		"ui: [\n":                                           "config.parse",
	}
	for content, key := range cases {
		path := write(t, content)
		_, err := Load(path)
		var message *i18n.Message
		if !errors.As(err, &message) || message.Key != key {
			t.Errorf("%q: got %v, want %s", content, err, key)
			continue
		}
		if message.Args["path"] != path {
			t.Errorf("%q: the error does not name the file", content)
		}
	}
}

// TestHostForms accepts IPv6 with or without brackets and localhost.
func TestHostForms(t *testing.T) {
	for host, address := range map[string]string{"'::'": "[::]:7878", "'[::1]'": "[::1]:7878", "localhost": "localhost:7878", "''": "127.0.0.1:7878"} {
		cfg, err := Load(write(t, "ui:\n  host: "+host+"\n"))
		if err != nil {
			t.Fatalf("%s: %v", host, err)
		}
		if cfg.UI.Address() != address {
			t.Errorf("%s: address %s, want %s", host, cfg.UI.Address(), address)
		}
	}
}

// TestRefusesOddFiles checks that a file that is too large or not a regular file is refused instead of read.
func TestRefusesOddFiles(t *testing.T) {
	large := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(large, append([]byte("log:\n  level: info\n"), make([]byte, maxFileBytes)...), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{large, t.TempDir()} {
		_, err := Load(path)
		var message *i18n.Message
		if !errors.As(err, &message) || message.Key != "config.read" {
			t.Errorf("%s: got %v, want config.read", path, err)
		}
	}
}

// TestOverride checks that values given to the process replace the file's UI address and are checked like the file.
func TestOverride(t *testing.T) {
	cfg, err := Load(write(t, "ui:\n  port: 9000\n  allowed_ips: [192.168.1.20]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Override("10.77.0.1", "3001", " 10.77.0.0/24, 203.0.113.9 ,", "flags"); err != nil {
		t.Fatal(err)
	}
	if cfg.UI.Address() != "10.77.0.1:3001" || cfg.UI.Local() || len(cfg.UI.AllowedIPs) != 2 {
		t.Fatalf("unexpected config: %+v", cfg.UI)
	}
	if !cfg.UI.Allows(netip.MustParseAddr("10.77.0.5")) || cfg.UI.Allows(netip.MustParseAddr("192.168.1.20")) {
		t.Fatal("the given list must replace the file's list")
	}

	// Empty values keep the file's settings.
	cfg, _ = Load(write(t, "ui:\n  port: 9000\n"))
	if err := cfg.Override("", "", "", "flags"); err != nil || cfg.UI.Address() != "127.0.0.1:9000" {
		t.Fatalf("empty values changed the config: %v %s", err, cfg.UI.Address())
	}

	for _, bad := range [][3]string{{"example.com", "", ""}, {"", "http", ""}, {"", "70000", ""}, {"", "", "10.0.0.0/33"}} {
		cfg := Default()
		err := cfg.Override(bad[0], bad[1], bad[2], "VALTOPO_UI_*")
		var message *i18n.Message
		if !errors.As(err, &message) || message.Args["path"] != "VALTOPO_UI_*" {
			t.Fatalf("%v must fail with the source named: %v", bad, err)
		}
	}
}
