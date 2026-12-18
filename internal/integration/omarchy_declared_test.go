package integration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const declaredOmarchyTuios = "/nix/store/0000-tuios-configured/bin/tuios"

func declaredOmarchy(t *testing.T) (Env, string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root can write to a mode 0555 folder")
	}
	env := renderEnv(t)
	store := filepath.Join(t.TempDir(), "share", "tuios", "omarchy", OmarchyPluginID)
	r, err := RenderOmarchy(env, declaredOmarchyTuios, store)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Files {
		if f.Anchor != AnchorOmarchyPlugin {
			continue
		}
		var text string
		if err := json.Unmarshal(f.Content, &text); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o444)
		if f.Executable {
			mode = 0o555
		}
		if err := os.WriteFile(filepath.Join(store, f.Path), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(store, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(store, 0o755) })
	if err := os.MkdirAll(filepath.Dir(OmarchyPluginDir(env)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(store, OmarchyPluginDir(env)); err != nil {
		t.Fatal(err)
	}
	return env, store
}

// TestDeclaredOmarchyPluginIsJudgedWhereItIs: a plugin built into a folder
// tuios cannot write (a Nix store path) and linked at Omarchy's plugin folder
// is declared. Status judges it against what this build renders for that
// folder running the tuios its manifest names, whatever tuios asks, and
// reports a plugin from another build as not current.
func TestDeclaredOmarchyPluginIsJudgedWhereItIs(t *testing.T) {
	env, store := declaredOmarchy(t)
	st, err := OmarchyStatusOf(env, "/usr/bin/tuios")
	if err != nil {
		t.Fatal(err)
	}
	if !st.Declared || st.Source != store || st.Command != declaredOmarchyTuios || st.PluginState != "current" {
		t.Fatalf("status of a declared plugin = %+v; want it declared from %s, running %s, current", st, store, declaredOmarchyTuios)
	}
	if err := os.Chmod(store, 0o755); err != nil {
		t.Fatal(err)
	}
	menu := filepath.Join(store, omarchyMenuScript)
	if err := os.Chmod(menu, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(menu, []byte("#!/bin/sh\n# another build\n"), 0o555); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(store, 0o555); err != nil {
		t.Fatal(err)
	}
	if st, err := OmarchyStatusOf(env, "/usr/bin/tuios"); err != nil || st.PluginState != "older" {
		t.Fatalf("a declared plugin that is not this build's read as %q, %v; want older", st.PluginState, err)
	}
}

// TestInstallLeavesADeclaredOmarchyPluginAlone: install and uninstall refuse
// a declared plugin folder with the reason, write no menu row, and leave the
// link in place, so the configuration that placed it stays its only owner.
func TestInstallLeavesADeclaredOmarchyPluginAlone(t *testing.T) {
	env, store := declaredOmarchy(t)
	for name, run := range map[string]func() (OmarchyResult, error){
		"install":   func() (OmarchyResult, error) { return OmarchyInstall(env, "/usr/bin/tuios", nil, true) },
		"uninstall": func() (OmarchyResult, error) { return OmarchyUninstall(env, "/usr/bin/tuios", nil) },
	} {
		if _, err := run(); err == nil || !strings.Contains(err.Error(), "cannot write") {
			t.Errorf("%s of a declared plugin = %v; want a refusal saying tuios cannot write the folder", name, err)
		}
	}
	if _, err := os.Stat(OmarchyMenuPath(env)); !os.IsNotExist(err) {
		t.Fatalf("install or uninstall wrote the menu file (%v)", err)
	}
	if real, err := filepath.EvalSymlinks(OmarchyPluginDir(env)); err != nil || real != store {
		t.Fatalf("the plugin link now resolves to %q (%v), want %s", real, err, store)
	}
}

// TestRenderOmarchyRefusesARelativeFolder: the manifest names the menu
// script by its full path, so a relative plugin folder is refused.
func TestRenderOmarchyRefusesARelativeFolder(t *testing.T) {
	if _, err := RenderOmarchy(renderEnv(t), "tuios", "share/tuios/omarchy"); err == nil {
		t.Fatal("render accepted a relative plugin folder")
	}
}
