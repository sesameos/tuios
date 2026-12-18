package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
)

func splitHomes(t *testing.T) (legacy, cur string) {
	t.Helper()
	root := t.TempDir()
	legacyBase, curBase := filepath.Join(root, "dot-config"), filepath.Join(root, "app-support")
	t.Setenv("XDG_CONFIG_HOME", legacyBase)
	t.Setenv("TUIOS_HARNESS_DIR", "")
	old := xdg.ConfigHome
	xdg.ConfigHome = curBase
	t.Cleanup(func() { xdg.ConfigHome = old })
	return filepath.Join(legacyBase, "tuios", "harnesses"), filepath.Join(curBase, "tuios", "harnesses")
}

func writeManifest(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mine.toml"), []byte("id = \"mine\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func collect(lines *[]string) func(string, ...any) {
	return func(f string, a ...any) { *lines = append(*lines, fmt.Sprintf(f, a...)) }
}

// TestLegacyManifestsMove: where config.toml's folder differs from
// ~/.config (macOS, Windows), manifests in the old folder move to UserDir
// once, so they keep loading.
//
// Negative control: without the rename, mine.toml is not in UserDir.
func TestLegacyManifestsMove(t *testing.T) {
	legacy, cur := splitHomes(t)
	writeManifest(t, legacy)
	var lines []string
	moveLegacyUserDir(collect(&lines))
	if _, err := os.Stat(filepath.Join(cur, "mine.toml")); err != nil {
		t.Fatalf("the manifest did not move to %s: %v (log %q)", cur, err, lines)
	}
	if _, err := os.Stat(legacy); err == nil {
		t.Error("the old folder is still there")
	}
	if len(lines) != 1 {
		t.Errorf("log = %q, want one line naming the move", lines)
	}
}

// TestLegacyManifestsBothThere: with manifests in both folders nothing moves
// and the log names both, so no file is dropped or chosen silently.
//
// Negative control: renaming over an existing UserDir fails or replaces it.
func TestLegacyManifestsBothThere(t *testing.T) {
	legacy, cur := splitHomes(t)
	writeManifest(t, legacy)
	writeManifest(t, cur)
	var lines []string
	moveLegacyUserDir(collect(&lines))
	if _, err := os.Stat(filepath.Join(legacy, "mine.toml")); err != nil {
		t.Errorf("the old manifest was touched: %v", err)
	}
	if len(lines) != 1 || !containsAll(lines[0], legacy, cur) || !contains(lines[0], "Move what you want") {
		t.Errorf("log = %q, want one line naming %s and %s", lines, legacy, cur)
	}
}

// TestLegacyManifestsLeftWithOverride: TUIOS_HARNESS_DIR names the folder,
// so nothing is moved into or out of the default ones.
func TestLegacyManifestsLeftWithOverride(t *testing.T) {
	legacy, cur := splitHomes(t)
	writeManifest(t, legacy)
	t.Setenv("TUIOS_HARNESS_DIR", filepath.Join(t.TempDir(), "override"))
	var lines []string
	moveLegacyUserDir(collect(&lines))
	if _, err := os.Stat(cur); err == nil || len(lines) != 0 {
		t.Errorf("moved with TUIOS_HARNESS_DIR set: log %q", lines)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !filepath.IsAbs(sub) || !contains(s, sub) {
			return false
		}
	}
	return true
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
