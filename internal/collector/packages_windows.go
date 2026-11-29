package collector

import (
	"context"

	"golang.org/x/sys/windows/registry"
)

// listPackages reads installed programs from the Registry "Uninstall" keys (64- and 32-bit views). winget is not
// used because it does not work under service accounts. System components (SystemComponent=1) are skipped.
func listPackages(ctx context.Context) (string, []rawPackage, error) {
	items := []rawPackage{}
	paths := []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`,
		`SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`,
	}
	for _, path := range paths {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, _ := key.ReadSubKeyNames(-1)
		for _, name := range names {
			if ctx.Err() != nil {
				key.Close()
				return "", nil, ctx.Err()
			}
			sub, err := registry.OpenKey(key, name, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			display, _, _ := sub.GetStringValue("DisplayName")
			version, _, _ := sub.GetStringValue("DisplayVersion")
			system, _, _ := sub.GetIntegerValue("SystemComponent")
			sub.Close()
			if display != "" && system != 1 {
				items = append(items, rawPackage{Name: display, Version: version})
			}
		}
		key.Close()
	}
	if len(items) == 0 {
		return "", nil, Unsupported("reason.noPackagesWindows")
	}
	return "windows", items, nil
}
