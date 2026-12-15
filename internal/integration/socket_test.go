package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestSocketKind: a socket tool is nc or socat, by name or by an absolute path
// to it. A relative path, another program, or a name that only contains one
// of them is none.
func TestSocketKind(t *testing.T) {
	for tool, want := range map[string]string{
		"":                             "",
		"nc":                           SocketNC,
		"socat":                        SocketSocat,
		"/usr/bin/nc":                  SocketNC,
		"/nix/store/x-socat/bin/socat": SocketSocat,
		"bin/socat":                    "",
		"./nc":                         "",
		"ncat":                         "",
		"/usr/bin/socat2":              "",
		"curl":                         "",
	} {
		if got := SocketKind(tool); got != want {
			t.Errorf("SocketKind(%q) = %q, want %q", tool, got, want)
		}
	}
}

// TestForwarderToolNamesThePinnedTool: the tool a hook command or a status
// line command forwards through is read back from the command as it was
// given, by name or by path, a path with a space in it included.
func TestForwarderToolNamesThePinnedTool(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the forwarder is sh")
	}
	for _, tool := range []string{"nc", "socat", "/usr/bin/nc", "/nix/store/abc-socat-1/bin/socat", "/opt/my tools/socat"} {
		run := Runner{Program: "/opt/tuios/bin/tuios", Socket: tool}
		if got := forwarderTool(run.command(ClaudeCode, 3)); got != tool {
			t.Errorf("hook forwarding through %q: read back %q", tool, got)
		}
		if got := forwarderTool(run.statusLineCommand("")); got != tool {
			t.Errorf("status line forwarding through %q: read back %q", tool, got)
		}
	}
	if got := forwarderTool(Runner{Program: "tuios"}.command(ClaudeCode, 3)); got != "" {
		t.Errorf("a hook that starts tuios names the tool %q", got)
	}
}

// TestChooseHookSocketProbesOnlyForAuto: none forwards through nothing, a
// tool by name or path is taken as given, and only auto, or a value the
// setting refuses, looks the machine over.
func TestChooseHookSocketProbesOnlyForAuto(t *testing.T) {
	looked := 0
	look := func(string) (string, error) { looked++; return "", exec.ErrNotFound }
	for setting, want := range map[string]string{
		"none":                         "",
		"nc":                           SocketNC,
		"SOCAT":                        SocketSocat,
		"/nix/store/x-socat/bin/socat": "/nix/store/x-socat/bin/socat",
	} {
		if got := ChooseHookSocket(setting, look); got != want {
			t.Errorf("ChooseHookSocket(%q) = %q, want %q", setting, got, want)
		}
	}
	if looked != 0 {
		t.Errorf("a setting other than auto looked up %d programs", looked)
	}
	for _, setting := range []string{"", "auto", "ncat"} {
		looked = 0
		if got := ChooseHookSocket(setting, look); got != "" {
			t.Errorf("ChooseHookSocket(%q) with nothing on PATH = %q", setting, got)
		}
		if looked == 0 && runtime.GOOS != "windows" {
			t.Errorf("ChooseHookSocket(%q) did not look the machine over", setting)
		}
	}
}

func placeRendered(t *testing.T, target *Target, env Env, r Rendered) {
	t.Helper()
	for _, f := range r.Files {
		if f.Format != RenderJSON {
			continue
		}
		path := renderedPath(t, target, env, f)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, f.Content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestStatusJudgesAPinnedToolByRunningIt: hooks and a status line rendered
// with an absolute socket tool are current on a machine whose PATH has no
// usable tool, because status runs the tool the hooks name. Hooks that name
// a tool that does not work are judged by the machine's own tool, and differ.
func TestStatusJudgesAPinnedToolByRunningIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the forwarder is sh")
	}
	socat, err := exec.LookPath("socat")
	if err != nil {
		t.Skip("socat is not on PATH")
	}
	if !probeSocketTool(socat) {
		t.Skip("the socat on PATH does not pass the probe")
	}
	target, _ := LookupTarget(ClaudeCode)

	env := renderEnv(t)
	r, err := target.Render(env, RenderOptions{Command: "/opt/tuios/bin/tuios", Socket: socat, StatusLine: true, NoSkill: true})
	if err != nil {
		t.Fatal(err)
	}
	placeRendered(t, target, env, r)
	st := target.Status(env, "/opt/tuios/bin/tuios")
	if !st.Installed || !st.Current {
		t.Errorf("hooks pinned to %s: installed %v, current %v: %v", socat, st.Installed, st.Current, st.Differs)
	}
	if st.StatusLine == nil || !st.StatusLine.Current {
		t.Errorf("status line pinned to %s: %+v, want current", socat, st.StatusLine)
	}

	broken := filepath.Join(t.TempDir(), "socat")
	env = renderEnv(t)
	r, err = target.Render(env, RenderOptions{Command: "/opt/tuios/bin/tuios", Socket: broken, StatusLine: true, NoSkill: true})
	if err != nil {
		t.Fatal(err)
	}
	placeRendered(t, target, env, r)
	st = target.Status(env, "/opt/tuios/bin/tuios")
	if st.Current || len(st.Differs) == 0 {
		t.Errorf("hooks pinned to a tool that does not exist read as current %v, differs %v", st.Current, st.Differs)
	}
	if st.StatusLine == nil || st.StatusLine.Current {
		t.Errorf("a status line pinned to a tool that does not exist: %+v, want not current", st.StatusLine)
	}
}
