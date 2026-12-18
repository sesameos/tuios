package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrg/xdg"
)

func readOnlyMain(t *testing.T, body string) (dir, main string) {
	t.Helper()
	dir = t.TempDir()
	main = filepath.Join(dir, "config.toml")
	if err := os.WriteFile(main, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(main, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(main, 0o600) })
	return dir, main
}

// TestReadOnlyMainCreatesMissingOptionalInclude: a config.toml from the Nix
// store names ?local.toml, which is not there yet. A save makes local.toml and
// writes the change to it.
//
// Negative control: with lastWritable not falling back to createAbsent, the
// save fails with errNoWritableFile and local.toml is never made.
func TestReadOnlyMainCreatesMissingOptionalInclude(t *testing.T) {
	dir, main := readOnlyMain(t, "include = [\"?local.toml\"]\n\n[appearance]\ntheme = \"nord\"\n")
	lc, err := loadLayered(main, true)
	if err != nil {
		t.Fatal(err)
	}
	note, err := applyChanges(lc, []configChange{{path: []string{"appearance", "border_style"}, value: "double"}})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	local := filepath.Join(dir, "local.toml")
	data, err := os.ReadFile(local)
	if err != nil {
		t.Fatalf("local.toml was not made: %v", err)
	}
	if !strings.Contains(string(data), "border_style") {
		t.Errorf("local.toml = %q, want the border_style change", data)
	}
	if !note.Empty() {
		t.Errorf("note = %q, want nothing to say: no file held the key", note.Message())
	}
	cfg, err := ReloadConfig(main)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Appearance.BorderStyle != "double" || cfg.Appearance.Theme != "nord" {
		t.Errorf("merged border_style=%q theme=%q", cfg.Appearance.BorderStyle, cfg.Appearance.Theme)
	}
}

// TestReadOnlyMainKeyStillRefuses: a key the read-only config.toml sets wins
// over the created local.toml, which comes before it in merge order, so the
// save refuses and names config.toml rather than writing a change that never
// applies.
//
// Negative control: without recomputing the holders after the insertion,
// the stale index points past config.toml and the write lands in local.toml.
func TestReadOnlyMainKeyStillRefuses(t *testing.T) {
	dir, main := readOnlyMain(t, "include = [\"?local.toml\"]\n\n[appearance]\ntheme = \"nord\"\n")
	lc, err := loadLayered(main, true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = applyChanges(lc, []configChange{{path: []string{"appearance", "theme"}, value: "dracula"}})
	if err == nil || !strings.Contains(err.Error(), "Change it there") {
		t.Fatalf("save of a key the read-only main sets: err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "local.toml")); err == nil {
		if data, _ := os.ReadFile(filepath.Join(dir, "local.toml")); strings.Contains(string(data), "dracula") {
			t.Errorf("local.toml holds the refused change: %q", data)
		}
	}
}

func withConfigHome(t *testing.T) string {
	t.Helper()
	t.Cleanup(xdg.Reload)
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_CONFIG_DIRS", filepath.Join(home, "none"))
	xdg.Reload()
	if err := os.MkdirAll(filepath.Join(home, "tuios"), 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(home, "tuios")
}

// TestStampFollowsIncludedLayers: an edit to an included file, or the
// appearance of an optional include, changes Stamp while config.toml stays
// byte for byte the same.
//
// Negative control: hashing only config.toml leaves Stamp unchanged across
// both edits.
func TestStampFollowsIncludedLayers(t *testing.T) {
	dir := withConfigHome(t)
	main := filepath.Join(dir, "config.toml")
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(main, "include = [\"nix.toml\", \"?local.toml\"]\n")
	write(filepath.Join(dir, "nix.toml"), "[appearance]\ntheme = \"nord\"\n")

	s0 := Stamp()
	if s0 == "" {
		t.Fatal("Stamp is empty with a config present")
	}
	if Stamp() != s0 {
		t.Fatal("Stamp is not stable over an unchanged config")
	}
	write(filepath.Join(dir, "nix.toml"), "[appearance]\ntheme = \"dracula\"\n")
	s1 := Stamp()
	if s1 == s0 {
		t.Error("an edit to an included file left Stamp unchanged")
	}
	write(filepath.Join(dir, "local.toml"), "")
	if Stamp() == s1 {
		t.Error("an optional include appearing left Stamp unchanged")
	}
}

// TestStampEmptyWithoutConfig: no config.toml anywhere, no stamp.
func TestStampEmptyWithoutConfig(t *testing.T) {
	withConfigHome(t)
	if s := Stamp(); s != "" {
		t.Errorf("Stamp = %q with no config", s)
	}
}
