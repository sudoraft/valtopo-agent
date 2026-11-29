// Package buildinfo holds the version and server address embedded at build time.
//
// Values are set with -ldflags by goreleaser (or go build):
//
//	-X github.com/sudoraft/valtopo-agent/internal/buildinfo.Version=1.0.0
//	-X github.com/sudoraft/valtopo-agent/internal/buildinfo.ServerURL=https://agent.valtopo.com
package buildinfo

import (
	"net"
	"net/url"
	"runtime"
	"strings"

	"github.com/sudoraft/valtopo-agent/internal/i18n"
)

var (
	// Version is the agent version.
	Version = "1.0.0-dev"
	// Commit is the git commit it was built from.
	Commit = ""
	// ServerURL is the Valtopo address the agent talks to. It is fixed and cannot be changed at runtime, on purpose:
	// a tampered configuration file or environment variable cannot redirect the agent's data to another server.
	ServerURL = "https://agent.valtopo.com"
)

// UserAgent is the client name sent with HTTP requests.
func UserAgent() string {
	return "valtopo-agent/" + Version + " (" + runtime.GOOS + "/" + runtime.GOARCH + ")"
}

// Server validates the embedded server address and returns it without a trailing "/".
// HTTPS is required; plain HTTP is accepted only for local development addresses (localhost, 127.0.0.1, ::1).
func Server() (string, error) {
	parsed, err := url.Parse(ServerURL)
	if err != nil || parsed.Host == "" {
		return "", i18n.New("error.serverUrl")
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && isLoopback(parsed.Hostname())) {
		return "", i18n.New("error.serverHttps")
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

// isLoopback reports whether host points at the local machine.
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
