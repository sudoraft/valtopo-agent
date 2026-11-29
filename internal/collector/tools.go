package collector

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Helper programs are run by absolute path, never looked up in PATH alone: the agent may run as root (or
// LocalSystem), and a program planted earlier in PATH would run with those rights.
//
//   - Tools that ship with the operating system (diskutil, plutil, pkgutil, launchctl, systemctl, rpm) are taken
//     from their fixed system locations (on Linux through systemTool).
//   - Optional third-party tools (smartctl, docker) may also come from PATH or a package manager's directory, but a
//     binary that other users could replace is refused (see trustedTool).

// errUntrustedTool reports that a helper program was found but could be replaced by another user.
var errUntrustedTool = errors.New("untrusted tool")

// errToolOutput reports that a helper program printed more than maxToolOutput.
var errToolOutput = errors.New("helper program printed too much output")

const (
	// maxToolOutput is the most standard output read from a helper program; maxToolErrors the most standard error
	// kept for error messages.
	maxToolOutput = 16 << 20
	maxToolErrors = 64 << 10
	// toolWaitDelay is how long a helper's output pipes are waited for after it exited or was killed; a child it
	// left behind could otherwise hold them open forever.
	toolWaitDelay = 2 * time.Second
)

// findTool locates an optional third-party tool: PATH first, then the given absolute locations. It returns the
// first trusted binary; untrusted is the first binary that was found but refused (for the collector's reason).
func findTool(name string, candidates ...string) (path, untrusted string) {
	if found, err := exec.LookPath(name); err == nil {
		candidates = append([]string{found}, candidates...)
	}
	for _, candidate := range candidates {
		resolved, ok := resolveTool(candidate)
		if !ok {
			continue
		}
		if trustedTool(resolved) == nil {
			return resolved, ""
		}
		if untrusted == "" {
			untrusted = candidate
		}
	}
	return "", untrusted
}

// resolveTool follows the symbolic links of an absolute path to the file itself. The resolved path is the one that
// is checked and run: a link in a directory another user can write to could be pointed elsewhere between the two.
func resolveTool(candidate string) (string, bool) {
	if !filepath.IsAbs(candidate) {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", false
	}
	if info, err := os.Stat(resolved); err != nil || info.IsDir() {
		return "", false
	}
	return resolved, true
}

// toolCommand prepares a helper program. It gets the agent's environment without the agent's own VALTOPO_*
// variables: the enrollment token may be passed that way, and no helper has a use for it.
func toolCommand(ctx context.Context, path string, args ...string) *exec.Cmd {
	command := exec.CommandContext(ctx, path, args...)
	command.Env = []string{}
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(variable), "VALTOPO_") {
			command.Env = append(command.Env, variable)
		}
	}
	command.WaitDelay = toolWaitDelay
	return command
}

// runTool runs a helper program and returns its standard output, like exec.Cmd.Output: an *exec.ExitError carries
// the standard error text. Output beyond maxToolOutput stops the program and is an error, so a helper cannot fill
// the agent's memory.
func runTool(command *exec.Cmd) ([]byte, error) {
	stdout := &limitedBuffer{limit: maxToolOutput}
	stderr := &limitedBuffer{limit: maxToolErrors, discard: true}
	command.Stdout, command.Stderr = stdout, stderr
	err := command.Run()
	if stdout.exceeded {
		return nil, errToolOutput
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		exitErr.Stderr = stderr.data
	}
	return stdout.data, err
}

// limitedBuffer collects written bytes up to a limit. Past the limit it either drops the rest silently (discard)
// or fails the write, which closes the helper's pipe.
type limitedBuffer struct {
	data     []byte
	limit    int
	discard  bool
	exceeded bool
}

func (b *limitedBuffer) Write(chunk []byte) (int, error) {
	if room := b.limit - len(b.data); len(chunk) > room {
		b.data = append(b.data, chunk[:room]...)
		b.exceeded = true
		if b.discard {
			return len(chunk), nil
		}
		return room, errToolOutput
	}
	b.data = append(b.data, chunk...)
	return len(chunk), nil
}
