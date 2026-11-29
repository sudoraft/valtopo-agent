package paths

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// IsAdmin reports whether the process runs elevated.
func IsAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

// SecureDataDir removes inherited permissions from the data directory: only SYSTEM, Administrators and the service
// account get access. ProgramData subdirectories are readable by all users by default, and a key encrypted with
// machine-scope DPAPI could be decrypted by any local user, so this ACL is mandatory. SIDs are language independent.
//
// It must run before anything is written to the directory. Any user may create folders in ProgramData, so the
// directory (or its parent) may have been created in advance by someone else; the owner of a folder keeps the
// right to change its permissions, so such a folder, or a junction in its place, is refused.
func SecureDataDir(account string) error {
	dir := DataDir()
	for _, path := range []string{filepath.Dir(dir), dir} {
		if err := checkOwner(path); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	args := []string{dir, "/inheritance:r", "/grant:r", "*S-1-5-18:(OI)(CI)F", "/grant:r", "*S-1-5-32-544:(OI)(CI)F"}
	if account != "" {
		args = append(args, "/grant:r", account+":(OI)(CI)M")
	}
	if output, err := exec.Command(icaclsPath(), args...).CombinedOutput(); err != nil {
		return fmt.Errorf("icacls: %v: %s", err, output)
	}
	return nil
}

// icaclsPath is the absolute path of icacls.exe, so a program planted earlier in PATH is never run elevated.
func icaclsPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "icacls.exe")
}

// checkOwner refuses an existing directory that is a link (junction or symlink) or that belongs to anyone other
// than SYSTEM, Administrators or the user running the installation. A missing directory is fine.
func checkOwner(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
		return fmt.Errorf("%s is not a plain directory; remove it and install again", path)
	}
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := descriptor.Owner()
	if err != nil {
		return err
	}
	if owner.IsWellKnown(windows.WinLocalSystemSid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
		return nil
	}
	if current, err := windows.GetCurrentProcessToken().GetTokenUser(); err == nil && windows.EqualSid(owner, current.User.Sid) {
		return nil
	}
	return fmt.Errorf("%s was created by another account (%s); remove it and install again", path, owner.String())
}
