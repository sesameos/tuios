package release

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestNewestInstalledDeclared: [daemon] binary names the build a Nix module
// manages. It is the answer, with its own --version, and nothing else is
// searched; a declared path that is relative, missing or not a file is an
// error, never a quiet fall back to PATH.
//
// Negative controls: without the declared branch the answer is this test
// binary; with the checks dropped, the relative, missing and folder cases
// return no error.
func TestNewestInstalledDeclared(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake tuios is a shell script")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "tuios")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'tuios version 9.9.9 [pure-Go backend]'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	path, version, err := NewestInstalled(bin)
	if err != nil || path != bin || version != "9.9.9" {
		t.Errorf("NewestInstalled(%s) = %q, %q, %v", bin, path, version, err)
	}
	for name, declared := range map[string]string{
		"relative": "bin/tuios",
		"missing":  filepath.Join(dir, "absent"),
		"folder":   dir,
	} {
		if p, _, err := NewestInstalled(declared); err == nil {
			t.Errorf("%s: NewestInstalled(%q) = %q with no error", name, declared, p)
		}
	}
}
