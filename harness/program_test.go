package harness

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const programHead = "id = \"x\"\n[detect]\ncomm = [\"xagent\"]\n"

// TestLaunchProgramAndResumeArgs: the program is named once, in [launch]
// program, and [resume] args holds only what follows it. A schema 1 manifest
// still loads, its argv[0] read as the program.
//
// Negative controls: Command ignoring [launch] program returns xagent for
// "absolute"; schema 1 not mapping argv[0] leaves Program empty for "v1".
func TestLaunchProgramAndResumeArgs(t *testing.T) {
	for _, tc := range []struct {
		name, body  string
		wantProgram string
		wantArgs    []string
	}{
		{"v2", "schema_version = 2\n" + programHead + `[launch]
program = "xagent-cli"
[resume]
args = ["--resume", "{session_id}"]`, "xagent-cli", []string{"--resume", "{session_id}"}},
		{"absolute", "schema_version = 2\n" + programHead + `[launch]
program = "/nix/store/abc-xagent-1.0/bin/xagent"
[resume]
args = ["--resume={session_id}"]`, "/nix/store/abc-xagent-1.0/bin/xagent", []string{"--resume={session_id}"}},
		{"v2 no program", "schema_version = 2\n" + programHead + `[resume]
args = ["resume", "{session_id}"]`, "xagent", []string{"resume", "{session_id}"}},
		{"v1", "schema_version = 1\n" + programHead + `[resume]
argv = ["xagent-cli", "--resume", "{session_id}"]`, "xagent-cli", []string{"--resume", "{session_id}"}},
		{"v1 same program", "schema_version = 1\n" + programHead + `[launch]
program = "xagent-cli"
[resume]
argv = ["xagent-cli", "--resume", "{session_id}"]`, "xagent-cli", []string{"--resume", "{session_id}"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := parseManifest(tc.name+".toml", []byte(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			if got := m.Command(); got != tc.wantProgram {
				t.Errorf("Command() = %q, want %q", got, tc.wantProgram)
			}
			if !slices.Equal(m.Resume.Args, tc.wantArgs) {
				t.Errorf("Resume.Args = %q, want %q", m.Resume.Args, tc.wantArgs)
			}
			if len(m.Resume.Argv) != 0 {
				t.Errorf("Resume.Argv = %q after load, want only args", m.Resume.Argv)
			}
		})
	}
}

// TestProgramFormsAreChecked: one form per schema, a program that cannot be
// typed unquoted is refused, and a schema 1 file cannot name two programs.
func TestProgramFormsAreChecked(t *testing.T) {
	for _, tc := range []struct{ name, body, wantErr string }{
		{"argv in v2", "schema_version = 2\n" + programHead + `[resume]
argv = ["xagent", "--resume", "{session_id}"]`, "schema 1"},
		{"args in v1", "schema_version = 1\n" + programHead + `[resume]
args = ["--resume", "{session_id}"]`, "schema 2"},
		{"two programs", "schema_version = 1\n" + programHead + `[launch]
program = "other"
[resume]
argv = ["xagent", "--resume", "{session_id}"]`, "names the program"},
		{"program with a space", "schema_version = 2\n" + programHead + `[launch]
program = "/opt/my agent/x"`, "program"},
		{"program is a flag", "schema_version = 2\n" + programHead + `[launch]
program = "--x"`, "program"},
		{"program holds the placeholder", "schema_version = 2\n" + programHead + `[launch]
program = "{session_id}"`, "program"},
		{"args without placeholder", "schema_version = 2\n" + programHead + `[resume]
args = ["--continue"]`, "does not hold"},
		{"args metacharacter", "schema_version = 2\n" + programHead + `[resume]
args = ["--resume", "{session_id}", ";"]`, "token 2"},
		{"unknown schema", "schema_version = 3\n" + programHead, "schema_version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseManifest(tc.name+".toml", []byte(tc.body))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("parse error = %v, want one naming %q", err, tc.wantErr)
			}
		})
	}
}

// TestLaunchDropIn: a <id>.d/*.toml file changes [launch] of a manifest
// without copying it. It applies after every whole-file manifest, later
// folders win, it may hold only [launch], and it must name a manifest that is
// there.
//
// Negative controls: without drop-ins Command stays "claude"; applying them
// before whole files lets a later whole file drop the program; decoding
// without DisallowUnknownFields accepts the [screen] drop-in.
func TestLaunchDropIn(t *testing.T) {
	sys, user := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(sys, "claude-code.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(sys, "claude-code.d"), "10-nix.toml", "[launch]\nprogram = \"/nix/store/abc-claude/bin/claude\"\n")
	r, errs := Load(sys)
	if len(errs) != 0 {
		t.Fatalf("load errors: %v", errs)
	}
	m := r.Lookup("claude-code")
	if got := m.Command(); got != "/nix/store/abc-claude/bin/claude" {
		t.Errorf("Command() = %q, want the drop-in program", got)
	}
	if m.Launch.ModelFlag != "--model" {
		t.Errorf("the drop-in dropped the bundled model_flag: %q", m.Launch.ModelFlag)
	}
	if len(m.Screen.Rule) == 0 || len(m.Resume.Args) == 0 {
		t.Error("the drop-in lost the bundled rules or resume args")
	}

	if err := os.MkdirAll(filepath.Join(user, "claude-code.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(user, "claude-code.d"), "10-mine.toml", "[launch]\nprogram = \"/home/u/bin/claude\"\n")
	r, errs = Load(sys, user)
	if len(errs) != 0 {
		t.Fatalf("load errors: %v", errs)
	}
	if got := r.Lookup("claude-code").Command(); got != "/home/u/bin/claude" {
		t.Errorf("Command() = %q, want the later folder's program", got)
	}

	bad := t.TempDir()
	for _, d := range []string{"claude-code.d", "nosuch.d"} {
		if err := os.MkdirAll(filepath.Join(bad, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(bad, "claude-code.d"), "screen.toml", "[screen]\nenabled = false\n")
	write(t, filepath.Join(bad, "nosuch.d"), "p.toml", "[launch]\nprogram = \"x\"\n")
	write(t, filepath.Join(bad, "claude-code.d"), "space.toml", "[launch]\nprogram = \"/opt/my agent/claude\"\n")
	r, errs = Load(bad)
	var joined strings.Builder
	for _, e := range errs {
		joined.WriteString(e.Error() + "\n")
	}
	for _, want := range []string{"screen", "nosuch", "program"} {
		if !strings.Contains(joined.String(), want) {
			t.Errorf("load errors do not name %q:\n%s", want, joined.String())
		}
	}
	if len(errs) != 3 {
		t.Errorf("got %d load errors, want 3:\n%s", len(errs), joined.String())
	}
	if got := r.Lookup("claude-code").Command(); got != "claude" {
		t.Errorf("a refused drop-in changed the program to %q", got)
	}
}

// TestQoderLaunchesItsCLI: start-agent and resume name the same program,
// qodercli, the binary Qoder's CLI installs.
func TestQoderLaunchesItsCLI(t *testing.T) {
	r, _ := Load()
	if got := r.Lookup("qoder").Command(); got != "qodercli" {
		t.Errorf("qoder Command() = %q, want qodercli", got)
	}
	if got := BundledCommand("qoder"); got != "qodercli" {
		t.Errorf("BundledCommand(qoder) = %q, want qodercli", got)
	}
}

// TestEveryBundledManifestIsSchema2: one form in the tree.
func TestEveryBundledManifestIsSchema2(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("manifests", "*.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		data := mustRead(t, p)
		if !strings.Contains(string(data), "schema_version = 2") {
			t.Errorf("%s is not schema 2", p)
		}
		if strings.Contains(string(data), "\nargv ") || strings.Contains(string(data), "\nargv=") {
			t.Errorf("%s still writes [resume] argv", p)
		}
	}
}
