package confdirs

import (
	"slices"
	"testing"

	"github.com/adrg/xdg"
)

func withXDG(t *testing.T, home string, dirs []string) {
	t.Helper()
	oldHome, oldDirs := xdg.ConfigHome, xdg.ConfigDirs
	xdg.ConfigHome, xdg.ConfigDirs = home, dirs
	t.Cleanup(func() { xdg.ConfigHome, xdg.ConfigDirs = oldHome, oldDirs })
}

// TestReadOrdersLowestPrecedenceFirst: $XDG_CONFIG_DIRS lists the most
// important folder first, so Read walks it backwards and ends with the
// person's own folder, which a caller letting later files win must reach last.
//
// Negative controls: walking XDG_CONFIG_DIRS forwards puts /etc/xdg last of
// the system folders; dropping the empty-entry check adds "tuios/themes".
func TestReadOrdersLowestPrecedenceFirst(t *testing.T) {
	withXDG(t, "/home/u/.config", []string{"/nix/profile/etc/xdg", "", "/etc/xdg"})
	got := Read("themes")
	want := []string{
		"/etc/xdg/tuios/themes",
		"/nix/profile/etc/xdg/tuios/themes",
		"/home/u/.config/tuios/themes",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Read = %q, want %q", got, want)
	}
}

// TestWriteIsTheUserFolder: writes never go to a system folder.
func TestWriteIsTheUserFolder(t *testing.T) {
	withXDG(t, "/home/u/.config", []string{"/etc/xdg"})
	if got := Write("layouts"); got != "/home/u/.config/tuios/layouts" {
		t.Errorf("Write = %q", got)
	}
}
