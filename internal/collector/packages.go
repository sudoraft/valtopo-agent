package collector

import (
	"context"
	"sort"
	"strings"
	"time"
)

// packagesCollector collects installed packages and their versions (inventory). Reading is platform specific
// (packages_<os>.go).
type packagesCollector struct{}

func (packagesCollector) ID() string                     { return "packages" }
func (packagesCollector) Kind() Kind                     { return KindInventory }
func (packagesCollector) DefaultEnabled() bool           { return true }
func (packagesCollector) DefaultInterval() time.Duration { return 6 * time.Hour }
func (packagesCollector) Hint() string                   { return "" }

func (packagesCollector) Collect(ctx context.Context, env *Env, out *Result) error {
	manager, raw, err := listPackages(ctx)
	if err != nil {
		return err
	}
	out.Packages = &PackageList{Manager: manager, Items: normalizePackages(raw, env.Filters.Packages)}
	return nil
}

// rawPackage is one package entry found by a reader.
type rawPackage struct {
	Name    string
	Version string
}

// normalizePackages makes package names unique, because the server stores packages by name. When several versions
// of the same name are installed (e.g. multiple kernels with rpm) the versions are sorted and joined with ", ".
// Privacy patterns are applied here.
func normalizePackages(raw []rawPackage, exclude []string) map[string]string {
	versions := map[string][]string{}
	for _, item := range raw {
		name := truncate(strings.TrimSpace(item.Name), 255)
		if name == "" || matchAny(exclude, name) {
			continue
		}
		versions[name] = append(versions[name], strings.TrimSpace(item.Version))
	}
	result := make(map[string]string, len(versions))
	for name, list := range versions {
		sort.Strings(list)
		result[name] = truncate(strings.Join(list, ", "), 255)
	}
	return result
}
