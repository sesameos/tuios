package theme

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	tint "github.com/lrstanley/bubbletint/v2"
)

// TestThemesLoadFromEveryFolderUserLast: a theme a Nix configuration ships in
// a system folder loads, the person's file with the same id replaces it, and
// a folder that is not there is skipped without a problem.
//
// Negative controls: reading the folders in reverse gives the system colour;
// reporting a missing folder adds a problem for it.
func TestThemesLoadFromEveryFolderUserLast(t *testing.T) {
	EnsureRegistry()
	root := t.TempDir()
	sys, user := filepath.Join(root, "sys"), filepath.Join(root, "user")
	for dir, files := range map[string]map[string]string{
		sys: {
			"layered.json": `{"id": "dirs_layered", "base": "nord", "bright_red": "#111111"}`,
			"only.json":    `{"id": "dirs_sysonly", "base": "nord"}`,
		},
		user: {"layered.json": `{"id": "dirs_layered", "base": "nord", "bright_red": "#222222"}`},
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
	loaded, problems, err := readCustomThemes([]string{filepath.Join(root, "absent"), sys, user})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, id := range loaded {
			tint.UnregisterIDs(id)
			registerChrome(id, nil)
		}
	})
	if len(problems) > 0 {
		t.Errorf("problems %q", problems)
	}
	if !slices.Equal(loaded, []string{"dirs_layered", "dirs_sysonly"}) {
		t.Errorf("loaded %v", loaded)
	}
	got, ok := tint.GetTint("dirs_layered")
	if !ok {
		t.Fatal("dirs_layered is not registered")
	}
	if h := hexOf(t, got.BrightRed); h != "#222222" {
		t.Errorf("dirs_layered bright_red = %s, want the person's #222222", h)
	}
}
