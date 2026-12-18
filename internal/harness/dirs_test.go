package harness

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/adrg/xdg"
)

// TestDirsSystemFoldersThenUser: manifests load from every system config
// folder before the person's, so a person's manifest wins on the same id;
// TUIOS_HARNESS_DIR replaces the person's folder and keeps the system ones.
//
// Negative control: Dirs returning UserDir alone drops the Nix folder.
func TestDirsSystemFoldersThenUser(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("TUIOS_HARNESS_DIR", "")
	oldHome, oldDirs := xdg.ConfigHome, xdg.ConfigDirs
	xdg.ConfigHome, xdg.ConfigDirs = home, []string{"/nix/profile/etc/xdg", "/etc/xdg"}
	t.Cleanup(func() { xdg.ConfigHome, xdg.ConfigDirs = oldHome, oldDirs })

	want := []string{
		"/etc/xdg/tuios/harnesses",
		"/nix/profile/etc/xdg/tuios/harnesses",
		filepath.Join(home, "tuios", "harnesses"),
	}
	if got := Dirs(); !slices.Equal(got, want) {
		t.Errorf("Dirs = %q, want %q", got, want)
	}
	t.Setenv("TUIOS_HARNESS_DIR", "/override")
	want[len(want)-1] = "/override"
	if got := Dirs(); !slices.Equal(got, want) {
		t.Errorf("with TUIOS_HARNESS_DIR, Dirs = %q, want %q", got, want)
	}
}
