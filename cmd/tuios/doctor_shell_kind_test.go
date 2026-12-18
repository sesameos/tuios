package main

import (
	"testing"

	"github.com/Gaurav-Gosain/tuios/internal/config"
)

// TestDoctorShellUsesTheDeclaredKind: doctor shell reports a wrapper declared
// bash in [shell] kind as set up by tuios, the way the daemon will start it,
// and one with no kind as a shell tuios leaves alone.
func TestDoctorShellUsesTheDeclaredKind(t *testing.T) {
	const wrapper = "/nix/store/0000-shell/bin/konductor-shell"
	none := func(string) ([]shellPane, bool) { return nil, false }
	r := doctorShell("", none, wrapper, "bash", config.ShellIntegrationAuto)
	if !r.SetUpByTuios || r.Shell != "bash" {
		t.Fatalf("a wrapper declared bash: set up %v, shell %q; want set up by tuios as bash", r.SetUpByTuios, r.Shell)
	}
	r = doctorShell("", none, wrapper, "", config.ShellIntegrationAuto)
	if r.SetUpByTuios || r.Shell != "konductor-shell" {
		t.Fatalf("an undeclared wrapper: set up %v, shell %q; want left alone under its own name", r.SetUpByTuios, r.Shell)
	}
}
