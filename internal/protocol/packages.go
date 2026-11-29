package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
)

// PackageHash is the digest of a package list: SHA-256 of "name\tversion\n" lines sorted by name.
// The server hashes its merged list the same way and asks for the full list when the digests differ.
func PackageHash(packages map[string]string) string {
	names := sortedNames(packages)
	hash := sha256.New()
	for _, name := range names {
		hash.Write([]byte(name + "\t" + packages[name] + "\n"))
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

// DiffPackages returns the difference between the last accepted list and the current one, sorted by name.
func DiffPackages(previous, current map[string]string) (added []Package, removed []Package, changed []PackageChange) {
	added, removed, changed = []Package{}, []Package{}, []PackageChange{}
	for _, name := range sortedNames(current) {
		version := current[name]
		old, existed := previous[name]
		switch {
		case !existed:
			added = append(added, Package{Name: name, Version: version})
		case old != version:
			changed = append(changed, PackageChange{Name: name, From: old, To: version})
		}
	}
	for _, name := range sortedNames(previous) {
		if _, still := current[name]; !still {
			removed = append(removed, Package{Name: name, Version: previous[name]})
		}
	}
	return added, removed, changed
}

// FullPackages returns the whole list sorted by name (sent in Added).
func FullPackages(current map[string]string) []Package {
	list := make([]Package, 0, len(current))
	for _, name := range sortedNames(current) {
		list = append(list, Package{Name: name, Version: current[name]})
	}
	return list
}

// sortedNames returns the map keys in order.
func sortedNames(packages map[string]string) []string {
	names := make([]string, 0, len(packages))
	for name := range packages {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
