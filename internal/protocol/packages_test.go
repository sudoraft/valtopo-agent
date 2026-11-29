package protocol

import "testing"

// TestPackageHashMatchesServer checks the digest against a fixed value shared with the server
// (Backend/pkg/utils/agent.utils_test.go uses the same value).
func TestPackageHashMatchesServer(t *testing.T) {
	got := PackageHash(map[string]string{"openssl": "3.0.13", "nginx": "1.27.3-1"})
	want := "sha256:d67f040febb14d45d51468e83ef66d4c33e6ae9a777d862828ad68754f55158d"
	if got != want {
		t.Fatalf("want %s, got %s", want, got)
	}
}

// TestDiffPackages checks that added, removed and changed packages are told apart.
func TestDiffPackages(t *testing.T) {
	previous := map[string]string{"apache2": "2.4.58-1", "openssl": "3.0.13-0ubuntu3.3", "curl": "8.5.0"}
	current := map[string]string{"nginx": "1.27.3-1", "openssl": "3.0.13-0ubuntu3.4", "curl": "8.5.0"}
	added, removed, changed := DiffPackages(previous, current)
	if len(added) != 1 || added[0].Name != "nginx" {
		t.Fatalf("wrong added: %+v", added)
	}
	if len(removed) != 1 || removed[0].Name != "apache2" {
		t.Fatalf("wrong removed: %+v", removed)
	}
	if len(changed) != 1 || changed[0].From != "3.0.13-0ubuntu3.3" || changed[0].To != "3.0.13-0ubuntu3.4" {
		t.Fatalf("wrong changed: %+v", changed)
	}
}
