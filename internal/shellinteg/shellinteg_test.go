//go:build unix

package shellinteg

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestDeclaredKindNamesAWrapper: a shell whose file name says nothing, such
// as a Nix wrapper, gets the marks when [shell] kind names it, and only then.
func TestDeclaredKindNamesAWrapper(t *testing.T) {
	const wrapper = "/nix/store/0000-shell/bin/konductor-shell"
	for _, c := range []struct {
		path, kind, want string
	}{
		{wrapper, "", ""},
		{wrapper, "bash", "bash"},
		{wrapper, "zsh", "zsh"},
		{"/run/current-system/sw/bin/zsh", "", "zsh"},
		{"/bin/zsh", "bash", "bash"},
		{"/bin/sh", "", ""},
	} {
		if got := Shell(c.path, c.kind); got != c.want {
			t.Errorf("Shell(%q, %q) = %q, want %q", c.path, c.kind, got, c.want)
		}
	}

	dir := t.TempDir()
	if err := Write(dir); err != nil {
		t.Fatal(err)
	}
	args, _, ok, err := Setup(wrapper, nil, Options{Kind: "bash", Dir: dir})
	if err != nil || !ok || !slices.Equal(args, []string{"--rcfile", filepath.Join(dir, "bash", "tuios.bash")}) {
		t.Fatalf("Setup of a wrapper declared bash = %v, %v, %v; want --rcfile into the declared folder", args, ok, err)
	}
	if _, _, ok, err := Setup(wrapper, nil, Options{Dir: dir}); ok || err != nil {
		t.Fatalf("Setup of an undeclared wrapper = %v, %v; want it started as it is", ok, err)
	}
}

// TestDeclaredDirIsReadNotWritten: with [shell] integration_dir naming a
// folder tuios shell-integration write filled, a pane reads its scripts from
// there and nothing is written under the state folder.
func TestDeclaredDirIsReadNotWritten(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if got, err := os.ReadFile(filepath.Join(dir, f.rel)); err != nil || string(got) != string(f.data) {
			t.Fatalf("Write left %s as %q, %v; want this build's script", f.rel, got, err)
		}
	}
	got, err := Dir(dir)
	if err != nil || got != dir {
		t.Fatalf("Dir(%q) = %q, %v; want the declared folder", dir, got, err)
	}
	_, env, ok, err := Setup("/bin/zsh", []string{"ZDOTDIR=/home/me/.zsh"}, Options{Dir: dir})
	if err != nil || !ok || !slices.Contains(env, "ZDOTDIR="+filepath.Join(dir, "zsh")) || !slices.Contains(env, ZDOTDIREnv+"=/home/me/.zsh") {
		t.Fatalf("Setup of zsh with a declared folder = %v, %v, %v; want ZDOTDIR in the declared folder and the user's carried past it", env, ok, err)
	}
	if _, err := os.Stat(Root()); !os.IsNotExist(err) {
		t.Fatalf("the state folder %s exists (%v); a declared folder must leave it unwritten", Root(), err)
	}
}

// TestDeclaredDirRefusesWhatIsNotThisBuild: a declared folder that is not
// absolute, misses a script or holds another build's turns the integration off
// with the reason, and nothing falls back to the state folder.
func TestDeclaredDirRefusesWhatIsNotThisBuild(t *testing.T) {
	other := t.TempDir()
	if err := Write(other); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "bash", "tuios.bash"), []byte("# another build\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"relative":      "shell-integration",
		"empty folder":  t.TempDir(),
		"another build": other,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Dir(dir); err == nil {
				t.Fatalf("Dir(%q) accepted it", dir)
			}
			args, _, ok, err := Setup("/bin/bash", nil, Options{Dir: dir})
			if ok || err == nil || args != nil {
				t.Fatalf("Setup with integration_dir %q = %v, %v, %v; want the integration off with an error", dir, args, ok, err)
			}
			if !strings.Contains(err.Error(), "integration_dir") {
				t.Errorf("the error %q does not name integration_dir", err)
			}
		})
	}
	if _, err := os.Stat(Root()); !os.IsNotExist(err) {
		t.Fatalf("the state folder %s exists (%v); a refused declared folder must not fall back to it", Root(), err)
	}
	if err := Write("relative"); err == nil {
		t.Fatal("Write accepted a relative folder")
	}
}

// TestLoginHonoursTheDeclaredKind: [shell] login on a wrapper declared bash
// keeps tuios's --rcfile and asks it for the login files; declared zsh gets
// -l; a wrapper with no kind gets the leading - of any other shell.
func TestLoginHonoursTheDeclaredKind(t *testing.T) {
	const wrapper = "/nix/store/0000-shell/bin/konductor-shell"
	bash := exec.Command(wrapper, "--rcfile", "/x/tuios.bash")
	Login(bash, "bash")
	if !slices.Contains(bash.Env, BashLoginEnv+"=1") || slices.Contains(bash.Args, "-l") {
		t.Fatalf("login on a wrapper declared bash: args %v env %v; want %s set and no -l", bash.Args, bash.Env, BashLoginEnv)
	}
	zsh := exec.Command(wrapper)
	Login(zsh, "zsh")
	if len(zsh.Args) < 2 || zsh.Args[1] != "-l" {
		t.Fatalf("login on a wrapper declared zsh: args %v; want -l", zsh.Args)
	}
	plain := exec.Command(wrapper)
	Login(plain, "")
	if plain.Args[0] != "-konductor-shell" {
		t.Fatalf("login on an undeclared wrapper: argv[0] %q; want the leading -", plain.Args[0])
	}
}
