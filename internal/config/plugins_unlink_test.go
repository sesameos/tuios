package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestUnlinkPluginInFileMatchesAsDiscoverReads: [plugins] dirs may name the
// plugin folder through ~ or a symlink; Discover finds the plugin at its real
// folder. Unlink removes every entry naming that folder, keeps the others,
// and disables the id.
//
// Negative control: comparing entries with == leaves the ~ and symlink
// entries behind, which is what the offline CLI did before.
func TestUnlinkPluginInFileMatchesAsDiscoverReads(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	plug := filepath.Join(home, "plug")
	other := filepath.Join(home, "other")
	for _, d := range []string{plug, other} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(home, "plug-link")
	if err := os.Symlink(plug, link); err != nil {
		t.Fatal(err)
	}
	cfgDir := t.TempDir()
	path := filepath.Join(cfgDir, "config.toml")
	body := "[plugins]\nenabled = [\"acme.plug\", \"acme.other\"]\ndirs = [\"~/plug\", \"" + link + "\", \"" + other + "\"]\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	dropped, changed, err := UnlinkPluginInFile(path, "acme.plug", []string{plug, filepath.Join(plug, "herdr-plugin.toml")})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Error("changed = false")
	}
	if want := []string{"~/plug", link}; !slices.Equal(dropped, want) {
		t.Errorf("dropped = %q, want %q", dropped, want)
	}
	got, err := PluginsInFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Dirs, []string{other}) {
		t.Errorf("dirs = %q, want only %q", got.Dirs, other)
	}
	if !slices.Equal(got.Enabled, []string{"acme.other"}) {
		t.Errorf("enabled = %q, want only acme.other", got.Enabled)
	}
}
