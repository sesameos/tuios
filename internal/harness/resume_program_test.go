package harness

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestResumeRunsTheProgramItWasStartedFrom: an agent started from a path,
// such as a Nix store path a wrapper kept as argv[0] with exec -a, resumes in
// that build. A path the pane's process could have planted is refused at both
// ends: a name the manifest does not detect the harness by, a relative path,
// and a stored record that was edited are never typed, and a path that is no
// longer a file falls back to the manifest's program.
//
// Negative controls: LaunchedFrom without the name check records /usr/bin/rm;
// ResumeArgv without its own check types the edited /bin/sh; without the
// file check it types the collected path.
func TestResumeRunsTheProgramItWasStartedFrom(t *testing.T) {
	dir := t.TempDir()
	claude := filepath.Join(dir, "bin", "claude")
	if err := os.MkdirAll(filepath.Dir(claude), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claude, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	r, _ := Load()

	l := r.LaunchedFrom("claude-code", []string{claude, "--model", "opus"})
	if l.Program != claude || !slices.Equal(l.Flags, []string{"--model", "opus"}) {
		t.Fatalf("LaunchedFrom = %+v", l)
	}
	argv, err := r.ResumeArgv("claude-code", "id-1", l)
	if want := []string{claude, "--resume", "id-1", "--model", "opus"}; err != nil || !slices.Equal(argv, want) {
		t.Fatalf("ResumeArgv = %q, %v; want %q", argv, err, want)
	}

	for name, argv0 := range map[string]string{
		"foreign name": "/usr/bin/rm",
		"relative":     "bin/claude",
		"bare":         "claude",
		"unsafe":       filepath.Join(dir, "a b", "claude"),
	} {
		if got := r.LaunchedFrom("claude-code", []string{argv0}).Program; got != "" {
			t.Errorf("%s: LaunchedFrom recorded %q", name, got)
		}
	}
	for name, program := range map[string]string{
		"edited record": "/bin/sh",
		"collected":     filepath.Join(dir, "gone", "claude"),
	} {
		argv, err := r.ResumeArgv("claude-code", "id-1", Launched{Program: program})
		if err != nil || len(argv) == 0 || argv[0] != "claude" {
			t.Errorf("%s: ResumeArgv = %q, %v; want the manifest's claude", name, argv, err)
		}
	}
}

// TestResumeRunsTheDeclaredProgram: a Nix module sets claude-code's program
// to its store path with a drop-in in a system harness folder. The resume
// offer then types that path, so the conversation reopens in the build the
// module manages, not whichever claude PATH finds; and the session id of a
// process started from that path is still read off its command line.
//
// Negative control: building the command from the detection name types
// "claude".
func TestResumeRunsTheDeclaredProgram(t *testing.T) {
	sys := t.TempDir()
	dropIns := filepath.Join(sys, "claude-code.d")
	if err := os.MkdirAll(dropIns, 0o700); err != nil {
		t.Fatal(err)
	}
	const program = "/nix/store/abc-claude-code-2.1.319/bin/claude"
	if err := os.WriteFile(filepath.Join(dropIns, "10-nix.toml"), []byte("[launch]\nprogram = \""+program+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, errs := Load(sys)
	if len(errs) != 0 {
		t.Fatalf("load errors: %v", errs)
	}
	argv, err := r.ResumeArgv("claude-code", "3f2a-9c", Launched{Flags: []string{"--model", "opus"}})
	if want := []string{program, "--resume", "3f2a-9c", "--model", "opus"}; err != nil || !slices.Equal(argv, want) {
		t.Fatalf("ResumeArgv = %q, %v; want %q", argv, err, want)
	}
	if got := r.RiskyFlags("claude-code", append(argv, "--dangerously-skip-permissions")); !slices.Equal(got, []string{"--dangerously-skip-permissions"}) {
		t.Errorf("RiskyFlags = %q", got)
	}
	if id, ok := r.ResumedSessionID("claude-code", []string{program, "--resume", "abc-1"}); !ok || id != "abc-1" {
		t.Errorf("ResumedSessionID = %q, %v", id, ok)
	}
}
