//go:build !windows

package collector

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestHealthArgs checks that a device name can never be read as a smartctl option.
func TestHealthArgs(t *testing.T) {
	cases := []struct {
		name, kind string
		want       []string
	}{
		{"/dev/sda", "", []string{"-H", "-A", "-j", "--", "/dev/sda"}},
		{"/dev/bus/0", "megaraid,1", []string{"-H", "-A", "-j", "-d", "megaraid,1", "--", "/dev/bus/0"}},
		{"--set=security-erase", "sat", []string{"-H", "-A", "-j", "-d", "sat", "--", "--set=security-erase"}},
	}
	for _, item := range cases {
		if got := healthArgs(item.name, item.kind); !slices.Equal(got, item.want) {
			t.Errorf("healthArgs(%q, %q) = %q, want %q", item.name, item.kind, got, item.want)
		}
	}
}

// TestRunSmartctl runs stand-ins for smartctl: valid JSON counts whatever the exit code, a denial in the messages
// becomes Denied, and output that is not JSON is an error instead of a panic or an empty result.
func TestRunSmartctl(t *testing.T) {
	dir := t.TempDir()
	run := func(script string) (*smartctlOutput, error) {
		tool := filepath.Join(dir, "smartctl")
		if err := os.WriteFile(tool, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		return runSmartctl(context.Background(), tool, "--scan", "-j")
	}

	info, err := run(`echo '{"smart_status":{"passed":true},"temperature":{"current":41},"devices":[{"name":"/dev/sda","type":"sat"}]}'; exit 4`)
	if err != nil || info.SmartStatus == nil || !info.SmartStatus.Passed || info.Temperature.Current != 41 || len(info.Devices) != 1 {
		t.Fatalf("valid output with a non-zero exit code: %+v %v", info, err)
	}

	_, err = run(`echo '{"smartctl":{"messages":[{"string":"Smartctl open device: /dev/sda failed: Permission denied"}]}}'; exit 2`)
	var status *StatusError
	if !errors.As(err, &status) || status.State != StateDenied {
		t.Fatalf("a denial must be reported as denied: %v", err)
	}

	hostile := []string{
		`exit 1`, `echo 'smartctl 6.6: unknown option -j'; exit 1`, `echo '{"devices":[{"name":7}]}'`,
		`echo '{"temperature":{"current":99999999999999999999}}'`, `echo '[]'`, `echo '{"devices":'`,
	}
	for _, script := range hostile {
		if info, err := run(script); err == nil {
			t.Errorf("%s: expected an error, got %+v", script, info)
		} else if errors.As(err, &status) {
			t.Errorf("%s: malformed output is not a denial: %v", script, err)
		}
	}
}
