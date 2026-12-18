package selfbin

import (
	"errors"
	"testing"
)

func same(pairs ...string) func(a, b string) bool {
	return func(a, b string) bool {
		for i := 0; i+1 < len(pairs); i += 2 {
			if (a == pairs[i] && b == pairs[i+1]) || (a == pairs[i+1] && b == pairs[i]) {
				return true
			}
		}
		return a == b
	}
}

func onPath(p string) func(string) (string, error) {
	return func(string) (string, error) {
		if p == "" {
			return "", errors.New("not found")
		}
		return p, nil
	}
}

// TestResolveOrder: a declared binary wins over everything, a wrapper that
// names this binary comes next, then the PATH entry that is this file as PATH
// names it, and the running executable is the last answer, marked when an
// upgrade moves it. A wrapper pair a pane inherited for another binary is not
// this tuios's.
//
// Negative controls: with PATH checked first, the declared and wrapper cases
// return the profile link; without the same-file check, another tuios on PATH
// is taken, and an inherited wrapper is taken for a binary it does not run.
func TestResolveOrder(t *testing.T) {
	store := "/nix/store/abc-tuios/bin/tuios"
	profile := "/home/u/.nix-profile/bin/tuios"
	wrapper := "/nix/store/def-tuios-configured/bin/tuios"
	for _, tc := range []struct {
		name string
		in   Inputs
		want Path
	}{
		{"declared", Inputs{Declared: "/run/current-system/sw/bin/tuios", Executable: store, LookPath: onPath(profile), SameFile: same(profile, store)},
			Path{Path: "/run/current-system/sw/bin/tuios", Declared: true}},
		{"path entry is this file", Inputs{Executable: store, LookPath: onPath(profile), SameFile: same(profile, store)},
			Path{Path: profile, OnPath: true}},
		{"path entry is another tuios", Inputs{Executable: store, LookPath: onPath("/usr/bin/tuios"), SameFile: same()},
			Path{Path: store, Versioned: true}},
		{"no tuios on path", Inputs{Executable: "/opt/tuios/tuios", LookPath: onPath(""), SameFile: same()},
			Path{Path: "/opt/tuios/tuios"}},
		{"deleted executable", Inputs{Executable: "/opt/tuios/tuios (deleted)", LookPath: onPath(""), SameFile: same()},
			Path{Path: "/opt/tuios/tuios"}},
		{"cellar", Inputs{Executable: "/opt/homebrew/Cellar/tuios/1.0/bin/tuios", LookPath: onPath(""), SameFile: same()},
			Path{Path: "/opt/homebrew/Cellar/tuios/1.0/bin/tuios", Versioned: true}},
		{"wrapper of this binary", Inputs{Wrapper: wrapper, Wrapped: store, Executable: store, LookPath: onPath(profile), SameFile: same(profile, store)},
			Path{Path: wrapper, Declared: true, Versioned: true}},
		{"declared over wrapper", Inputs{Declared: "/run/current-system/sw/bin/tuios", Wrapper: wrapper, Wrapped: store, Executable: store, SameFile: same()},
			Path{Path: "/run/current-system/sw/bin/tuios", Declared: true}},
		{"inherited wrapper of another binary", Inputs{Wrapper: wrapper, Wrapped: "/nix/store/old-tuios/bin/tuios", Executable: store, LookPath: onPath(profile), SameFile: same(profile, store)},
			Path{Path: profile, OnPath: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Resolve(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("Resolve = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestResolveRefusesARelativeDeclaredBinary: [daemon] binary that is not
// absolute is an error, never a quiet fall back to PATH.
func TestResolveRefusesARelativeDeclaredBinary(t *testing.T) {
	if _, err := Resolve(Inputs{Declared: "bin/tuios", Executable: "/opt/tuios"}); err == nil {
		t.Fatal("a relative [daemon] binary was accepted")
	}
	if _, err := Resolve(Inputs{Wrapper: "bin/tuios", Wrapped: "/opt/tuios", Executable: "/opt/tuios", SameFile: same()}); err == nil {
		t.Fatal("a relative TUIOS_WRAPPER was accepted")
	}
}
