package theme

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/adrg/xdg"
)

// TestGlyphSetsLoadFromEveryFolderUserLast: a glyph set in a system config
// folder loads, the person's set with the same id replaces it, and a missing
// folder is no problem.
//
// Negative controls: reading GlyphsWriteDir alone drops dirs_sysonly;
// reading the folders in reverse gives the system bullet.
func TestGlyphSetsLoadFromEveryFolderUserLast(t *testing.T) {
	root := t.TempDir()
	home, sys := filepath.Join(root, "home"), filepath.Join(root, "sys")
	oldHome, oldDirs := xdg.ConfigHome, xdg.ConfigDirs
	xdg.ConfigHome, xdg.ConfigDirs = home, []string{filepath.Join(root, "absent"), sys}
	t.Cleanup(func() {
		xdg.ConfigHome, xdg.ConfigDirs = oldHome, oldDirs
		ReloadGlyphSets()
	})
	for dir, files := range map[string]map[string]string{
		filepath.Join(sys, "tuios", "glyphs"): {
			"layered.json": `{"id": "dirs_layered", "bullet": "a"}`,
			"only.json":    `{"id": "dirs_sysonly", "bullet": "c"}`,
		},
		filepath.Join(home, "tuios", "glyphs"): {"layered.json": `{"id": "dirs_layered", "bullet": "b"}`},
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	loaded, problems := ReloadGlyphSets()
	if len(problems) > 0 {
		t.Errorf("problems %q", problems)
	}
	if !slices.Equal(loaded, []string{"dirs_layered", "dirs_sysonly"}) {
		t.Errorf("loaded %v", loaded)
	}
	if got := ResolveGlyphSet("dirs_layered").Bullet; got != "b" {
		t.Errorf("dirs_layered bullet = %q, want the person's b", got)
	}
}
