package localui

import "runtime"

// platformName is the operating system and architecture, e.g. "linux/amd64".
func platformName() string { return runtime.GOOS + "/" + runtime.GOARCH }
