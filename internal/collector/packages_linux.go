package collector

import (
	"bufio"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sudoraft/valtopo-agent/internal/paths"
)

// listPackages reads the package databases directly (dpkg, apk, pacman); they are world-readable, so root is not
// needed. The rpm database is binary, so the rpm command is used.
func listPackages(ctx context.Context) (string, []rawPackage, error) {
	if items, err := readDpkg(paths.HostPath("/var/lib/dpkg/status")); err == nil {
		return "dpkg", items, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", nil, permissionAware(err)
	}
	if items, err := readApk(paths.HostPath("/lib/apk/db/installed")); err == nil {
		return "apk", items, nil
	}
	if items, err := readPacman(paths.HostPath("/var/lib/pacman/local")); err == nil && len(items) > 0 {
		return "pacman", items, nil
	}
	if rpm := systemTool("/usr/bin/rpm", "/bin/rpm"); rpm != "" {
		items, err := readRpm(ctx, rpm)
		return "rpm", items, err
	}
	return "", nil, Unsupported("reason.noPackageManager")
}

// readDpkg reads installed packages from the dpkg status file. Multi-arch packages become "name:arch".
func readDpkg(file string) ([]rawPackage, error) {
	handle, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	items := []rawPackage{}
	var name, version, status, arch, multiArch string
	flush := func() {
		if name != "" && strings.HasSuffix(status, " installed") {
			if multiArch == "same" && arch != "" && arch != "all" {
				name += ":" + arch
			}
			items = append(items, rawPackage{Name: name, Version: version})
		}
		name, version, status, arch, multiArch = "", "", "", "", ""
	}
	scanner := bufio.NewScanner(handle)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			flush()
			continue
		}
		key, value, ok := strings.Cut(line, ": ")
		if !ok {
			continue
		}
		switch key {
		case "Package":
			name = value
		case "Version":
			version = value
		case "Status":
			status = value
		case "Architecture":
			arch = value
		case "Multi-Arch":
			multiArch = value
		}
	}
	flush()
	return items, scanner.Err()
}

// readApk reads packages from the Alpine apk database (P: name, V: version).
func readApk(file string) ([]rawPackage, error) {
	handle, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	items := []rawPackage{}
	var current rawPackage
	scanner := bufio.NewScanner(handle)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if current.Name != "" {
				items = append(items, current)
			}
			current = rawPackage{}
		case strings.HasPrefix(line, "P:"):
			current.Name = line[2:]
		case strings.HasPrefix(line, "V:"):
			current.Version = line[2:]
		}
	}
	if current.Name != "" {
		items = append(items, current)
	}
	return items, scanner.Err()
}

// readPacman reads packages from the desc files of the Arch pacman local database.
func readPacman(dir string) ([]rawPackage, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	items := []rawPackage{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name(), "desc"))
		if err != nil {
			continue
		}
		lines := strings.Split(string(data), "\n")
		var item rawPackage
		for i := 0; i+1 < len(lines); i++ {
			switch lines[i] {
			case "%NAME%":
				item.Name = lines[i+1]
			case "%VERSION%":
				item.Version = lines[i+1]
			}
		}
		if item.Name != "" {
			items = append(items, item)
		}
	}
	return items, nil
}

// readRpm lists installed packages with the rpm command. Inside Docker the host database is read with --root.
func readRpm(ctx context.Context, rpm string) ([]rawPackage, error) {
	args := []string{"-qa", "--queryformat", "%{NAME}\t%{EPOCHNUM}:%{VERSION}-%{RELEASE}\n"}
	if root := os.Getenv("HOST_ROOT"); root != "" {
		args = append([]string{"--root", root}, args...)
	}
	output, err := runTool(toolCommand(ctx, rpm, args...))
	if err != nil {
		return nil, permissionAware(err)
	}
	return parseRpm(string(output)), nil
}

// parseRpm reads the "name<TAB>epoch:version-release" lines readRpm asks rpm for.
func parseRpm(output string) []rawPackage {
	items := []rawPackage{}
	for _, line := range strings.Split(output, "\n") {
		name, version, ok := strings.Cut(line, "\t")
		if ok {
			items = append(items, rawPackage{Name: name, Version: strings.TrimPrefix(version, "0:")})
		}
	}
	return items
}
