// Package paths decides where the agent keeps its data on each operating system.
package paths

import (
	"os"
	"path/filepath"
	"runtime"
)

// DataDir is the directory that holds the database. VALTOPO_DATA_DIR overrides it (Docker image, development).
func DataDir() string {
	if dir := os.Getenv("VALTOPO_DATA_DIR"); dir != "" {
		return dir
	}
	switch runtime.GOOS {
	case "windows":
		base := os.Getenv("ProgramData")
		if base == "" {
			base = `C:\ProgramData`
		}
		return filepath.Join(base, "Valtopo", "Agent")
	case "darwin":
		return "/Library/Application Support/Valtopo/Agent"
	default:
		return "/var/lib/valtopo-agent"
	}
}

// Database is the path of the SQLite database.
func Database() string {
	return filepath.Join(DataDir(), "agent.db")
}

// HostPath maps a path to the host filesystem when running in Docker. The image mounts the host root read-only at
// /host and HOST_ROOT points at it; on a normal installation the path is returned unchanged.
func HostPath(path string) string {
	if root := os.Getenv("HOST_ROOT"); root != "" {
		return filepath.Join(root, path)
	}
	return path
}

// Config is the path of the configuration file (config.yaml next to the database). VALTOPO_CONFIG overrides it.
func Config() string {
	if file := os.Getenv("VALTOPO_CONFIG"); file != "" {
		return file
	}
	return filepath.Join(DataDir(), "config.yaml")
}
