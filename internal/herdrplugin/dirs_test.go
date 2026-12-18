package herdrplugin

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/adrg/xdg"
)

func setConfigDirs(t *testing.T, home string, dirs []string) {
	t.Helper()
	oldHome, oldDirs := xdg.ConfigHome, xdg.ConfigDirs
	xdg.ConfigHome, xdg.ConfigDirs = home, dirs
	t.Cleanup(func() { xdg.ConfigHome, xdg.ConfigDirs = oldHome, oldDirs })
}

// TestDefaultDirsWritableAndShared: the writable folders sit under
// $XDG_CONFIG_HOME/tuios whatever config.toml tuios read, and the system
// folders' plugins folders come highest precedence first.
//
// Negative control: dropping the reverse lists /etc/xdg before the Nix
// profile folder.
func TestDefaultDirsWritableAndShared(t *testing.T) {
	setConfigDirs(t, "/home/u/.config", []string{"/nix/profile/etc/xdg", "/etc/xdg"})
	d := DefaultDirs([]string{"/x"})
	if d.TuiosConfig != "/home/u/.config/tuios" {
		t.Errorf("TuiosConfig = %q", d.TuiosConfig)
	}
	if d.PluginsDir() != "/home/u/.config/tuios/plugins" {
		t.Errorf("PluginsDir = %q", d.PluginsDir())
	}
	want := []string{"/nix/profile/etc/xdg/tuios/plugins", "/etc/xdg/tuios/plugins"}
	if !slices.Equal(d.Shared, want) {
		t.Errorf("Shared = %q, want %q", d.Shared, want)
	}
	if !slices.Equal(d.Extra, []string{"/x"}) {
		t.Errorf("Extra = %q", d.Extra)
	}
}

func writeHerdrManifest(t *testing.T, dir, id string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "id = \"" + id + "\"\nname = \"P\"\nversion = \"0.1.0\"\nmin_herdr_version = \"0.9.0\"\n"
	if err := os.WriteFile(filepath.Join(dir, ManifestName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestDiscoverReadsSharedAfterUser: a plugin a Nix configuration ships in a
// system plugins folder is found; the person's own copy of the same id wins
// and the shared copy is shadowed.
//
// Negative control: without Shared in the scan, test.shared is not listed;
// with Shared before PluginsDir, the shared copy of test.same runs.
func TestDiscoverReadsSharedAfterUser(t *testing.T) {
	root := t.TempDir()
	user := filepath.Join(root, "home", "tuios")
	shared := filepath.Join(root, "sys", "tuios", "plugins")
	writeHerdrManifest(t, filepath.Join(user, "plugins", "same"), "test.same")
	writeHerdrManifest(t, filepath.Join(shared, "same"), "test.same")
	writeHerdrManifest(t, filepath.Join(shared, "only"), "test.shared")

	d := Dirs{TuiosConfig: user, Shared: []string{shared}, TuiosState: filepath.Join(root, "state")}
	entries := Discover(d, []string{"test.same", "test.shared"})

	runs := Find(entries, "test.same")
	if runs == nil || !runs.Runnable() {
		t.Fatalf("test.same does not run: %+v", runs)
	}
	if want := filepath.Join(user, "plugins", "same"); filepath.Dir(runs.Path) != want {
		t.Errorf("test.same runs from %q, want the person's copy in %q", runs.Path, want)
	}
	shadowed := 0
	for _, e := range entries {
		if e.ID == "test.same" && e.Err != nil && e.Err.Code == ErrPluginIDShadowed {
			shadowed++
		}
	}
	if shadowed != 1 {
		t.Errorf("shadowed copies of test.same = %d, want 1", shadowed)
	}
	if s := Find(entries, "test.shared"); s == nil || !s.Runnable() {
		t.Errorf("the shared-only plugin is not found or does not run: %+v", s)
	}
}

// TestSharedNativePluginIsApprovedByItsConfiguration: a tuios plugin in a
// shared plugins folder (a system or Nix configuration folder) is approved by
// that configuration, holds the grants its manifest asks for, and runs with
// no answer on this machine; the same plugin in the person's own plugins
// folder still waits for an answer.
//
// Negative control: without the shared origin the declared copy waits; with
// every plugins folder treated as shared the person's copy runs unasked.
func TestSharedNativePluginIsApprovedByItsConfiguration(t *testing.T) {
	root := t.TempDir()
	user := filepath.Join(root, "home", "tuios")
	shared := filepath.Join(root, "sys", "tuios", "plugins")
	write := func(dir, id string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		body := "api = 1\nid = \"" + id + "\"\nname = \"P\"\nversion = \"0.1.0\"\n[permissions]\ngrants = [\"read\"]\n"
		if err := os.WriteFile(filepath.Join(dir, NativeManifestName), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(shared, "declared"), "test.declared")
	write(filepath.Join(user, "plugins", "own"), "test.own")

	d := Dirs{TuiosConfig: user, Shared: []string{shared}, TuiosState: filepath.Join(root, "state")}
	entries := Discover(d, []string{"test.declared", "test.own"})

	e := Find(entries, "test.declared")
	if e == nil || e.Origin != OriginShared || !e.Runnable() || e.Plugin.Approval != ApprovalDeclared || !slices.Equal(e.Plugin.Held, []string{"read"}) {
		t.Fatalf("the shared native plugin = %+v; want origin shared, approved by its configuration, holding read, runnable", e)
	}
	own := Find(entries, "test.own")
	if own == nil || own.Origin != OriginTuios || own.Runnable() || own.Plugin.Approval != ApprovalWaiting {
		t.Fatalf("the person's own native plugin = %+v; want it waiting for an answer", own)
	}
	if _, err := os.Stat(d.ApprovalsPath()); !os.IsNotExist(err) {
		t.Fatalf("discovery wrote an approvals file (%v)", err)
	}
}
