package layouttmpl

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
)

func writeTemplate(t *testing.T, dir string, tmpl Template) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(tmpl)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fileName(tmpl.Name)), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestTemplatesReadEveryFolderWriteTheUsers: a layout a Nix configuration
// ships in a system folder lists and loads; the person's layout with the same
// name replaces it in both; Save writes the person's folder only.
//
// Negative controls: listing Dir alone drops sysonly; Load walking the
// folders forwards gives the system description.
func TestTemplatesReadEveryFolderWriteTheUsers(t *testing.T) {
	root := t.TempDir()
	home, sys := filepath.Join(root, "home"), filepath.Join(root, "sys")
	oldHome, oldDirs := xdg.ConfigHome, xdg.ConfigDirs
	xdg.ConfigHome, xdg.ConfigDirs = home, []string{sys}
	t.Cleanup(func() { xdg.ConfigHome, xdg.ConfigDirs = oldHome, oldDirs })

	sysDir := filepath.Join(sys, "tuios", "layouts")
	writeTemplate(t, sysDir, Template{Name: "dev", Description: "sys", Version: Version})
	writeTemplate(t, sysDir, Template{Name: "sysonly", Description: "sys", Version: Version})
	writeTemplate(t, Dir(), Template{Name: "dev", Description: "user", Version: Version})

	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, tm := range list {
		got[tm.Name] = tm.Description
	}
	if len(got) != 2 || got["dev"] != "user" || got["sysonly"] != "sys" {
		t.Errorf("List = %v", got)
	}
	if tm, err := Load("dev"); err != nil || tm.Description != "user" {
		t.Errorf("Load(dev) = %q, %v; want the person's", tm.Description, err)
	}
	if tm, err := Load("sysonly"); err != nil || tm.Description != "sys" {
		t.Errorf("Load(sysonly) = %q, %v", tm.Description, err)
	}
	if err := Save(Template{Name: "new", Version: Version}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "tuios", "layouts", "new.json")); err != nil {
		t.Errorf("Save did not write the person's folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sysDir, "new.json")); err == nil {
		t.Error("Save wrote the system folder")
	}
}
