package integration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func renderEnv(t *testing.T) Env {
	t.Helper()
	return Env{
		Home:       t.TempDir(),
		Getenv:     func(string) string { return "" },
		LookPath:   func(string) (string, error) { return "", os.ErrNotExist },
		HookSocket: func() string { return "" },
	}
}

func renderedPath(t *testing.T, target *Target, env Env, f RenderedFile) string {
	t.Helper()
	switch f.Anchor {
	case AnchorConfig:
		return filepath.Join(target.ConfigDir(env), filepath.FromSlash(f.Path))
	case AnchorHome:
		return filepath.Join(env.Home, filepath.FromSlash(f.Path))
	}
	t.Fatalf("%s: unknown anchor %q", f.Path, f.Anchor)
	return ""
}

// TestRenderIsWhatInstallWrites holds render to install: for every harness,
// installing every part tuios offers it (hooks or plugin, MCP server, status
// line, skill) into a home with none of them leaves on disk exactly the files
// render prints, and nothing render leaves out.
//
// Negative control: a render that drops a hook event, names another program
// or leaves out the MCP entry gives a file that differs from the installed one.
func TestRenderIsWhatInstallWrites(t *testing.T) {
	for _, target := range Targets() {
		t.Run(target.ID, func(t *testing.T) {
			env := renderEnv(t)
			if err := os.MkdirAll(target.ConfigDir(env), 0o755); err != nil {
				t.Fatal(err)
			}
			opts := RenderOptions{Command: "tuios", MCP: target.SupportsMCP(), StatusLine: target.SupportsStatusLine()}
			if _, err := target.Install(env, opts.Command); err != nil {
				t.Fatalf("install: %v", err)
			}
			if opts.MCP {
				if _, err := target.InstallMCP(env, opts.Command, false); err != nil {
					t.Fatalf("install the MCP server: %v", err)
				}
			}
			if opts.StatusLine {
				if _, err := target.InstallStatusLine(env, opts.Command, ""); err != nil {
					t.Fatalf("install the status line: %v", err)
				}
			}
			if target.SupportsSkill() {
				if _, err := target.InstallSkill(env); err != nil {
					t.Fatalf("install the skill: %v", err)
				}
			}
			r, err := target.Render(env, opts)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if r.Harness != target.ID || r.Version != target.Version {
				t.Fatalf("render names %s v%d, want %s v%d", r.Harness, r.Version, target.ID, target.Version)
			}
			rendered := map[string]bool{}
			for _, f := range r.Files {
				path := renderedPath(t, target, env, f)
				rendered[path] = true
				disk, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("%s: install wrote no file there: %v", path, err)
				}
				if f.Format == RenderJSON {
					if !sameJSON(disk, f.Content) {
						t.Errorf("%s: render gives\n%s\ninstall wrote\n%s", path, f.Content, disk)
					}
					continue
				}
				var text string
				if err := json.Unmarshal(f.Content, &text); err != nil {
					t.Fatalf("%s: %s content is not a string: %v", path, f.Format, err)
				}
				if text != string(disk) {
					t.Errorf("%s: render gives\n%s\ninstall wrote\n%s", path, text, disk)
				}
			}
			for _, path := range target.Paths(env) {
				if _, err := os.Stat(path); err == nil && !rendered[path] {
					t.Errorf("install wrote %s, which render leaves out", path)
				}
			}
		})
	}
}

func checkRendered(t *testing.T, r Rendered, root map[string]string) {
	t.Helper()
	for _, f := range r.Files {
		dir, ok := root[f.Anchor]
		if !ok {
			t.Fatalf("%s: unexpected anchor %q", f.Path, f.Anchor)
		}
		path := filepath.Join(dir, filepath.FromSlash(f.Path))
		disk, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: install wrote no file there: %v", path, err)
		}
		var text string
		if err := json.Unmarshal(f.Content, &text); err != nil {
			t.Fatalf("%s: content is not a string: %v", path, err)
		}
		if text != string(disk) {
			t.Errorf("%s: render gives\n%s\ninstall wrote\n%s", path, text, disk)
		}
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if exec := fi.Mode()&0o111 != 0; exec != f.Executable {
			t.Errorf("%s: install made it executable %v, render says %v", path, exec, f.Executable)
		}
	}
}

// TestRenderRexIsWhatInstallWrites holds RenderRex to RexInstall, with and
// without backend mode, into a Rex config that has neither file.
func TestRenderRexIsWhatInstallWrites(t *testing.T) {
	for _, backend := range []bool{false, true} {
		env := renderEnv(t)
		rex := func(...string) (string, error) { return "", nil }
		if _, err := RexInstall(env, rex, false, backend); err != nil {
			t.Fatalf("backend %v: install: %v", backend, err)
		}
		checkRendered(t, RenderRex(env, backend), map[string]string{AnchorRex: filepath.Dir(RexConfigPath(env))})
	}
}

// TestRenderOmarchyIsWhatInstallWrites holds RenderOmarchy to OmarchyInstall:
// the plugin's files with the program they run, the menu script executable,
// and the menu file with the tuios row.
func TestRenderOmarchyIsWhatInstallWrites(t *testing.T) {
	env := renderEnv(t)
	if err := os.MkdirAll(OmarchyDir(env), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := OmarchyInstall(env, "/opt/tuios/bin/tuios", nil, false); err != nil {
		t.Fatalf("install: %v", err)
	}
	r, err := RenderOmarchy(env, "/opt/tuios/bin/tuios", "")
	if err != nil {
		t.Fatal(err)
	}
	checkRendered(t, r, map[string]string{AnchorHome: env.Home, AnchorOmarchyPlugin: OmarchyPluginDir(env)})
}

// TestRenderedEntriesReadAsCurrent: entries placed from render's output, the
// way a declarative configuration places them, are what status calls
// installed and current.
func TestRenderedEntriesReadAsCurrent(t *testing.T) {
	target, ok := LookupTarget(ClaudeCode)
	if !ok {
		t.Fatal("no claude-code target")
	}
	env := renderEnv(t)
	r, err := target.Render(env, RenderOptions{Command: "/opt/tuios/bin/tuios", MCP: true, StatusLine: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Files {
		path := renderedPath(t, target, env, f)
		data := []byte(f.Content)
		if f.Format != RenderJSON {
			var text string
			if err := json.Unmarshal(f.Content, &text); err != nil {
				t.Fatal(err)
			}
			data = []byte(text)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	st := target.Status(env, "/opt/tuios/bin/tuios")
	if !st.Installed || !st.Current {
		t.Errorf("hooks: installed %v, current %v, want both: %v", st.Installed, st.Current, st.Differs)
	}
	if st.MCP == nil || !st.MCP.Current {
		t.Errorf("MCP server: %+v, want current", st.MCP)
	}
	if st.StatusLine == nil || !st.StatusLine.Current {
		t.Errorf("status line: %+v, want current", st.StatusLine)
	}
	if st.Skill == nil || !st.Skill.Current {
		t.Errorf("skill: %+v, want current", st.Skill)
	}
}

// TestRenderRefusesWhatInstallRefuses: render takes no choice install would
// not make, and names the valid ones.
func TestRenderRefusesWhatInstallRefuses(t *testing.T) {
	env := renderEnv(t)
	claude, _ := LookupTarget(ClaudeCode)
	crush, _ := LookupTarget(Crush)
	for name, tc := range map[string]struct {
		target *Target
		opts   RenderOptions
	}{
		"an unknown socket tool":          {claude, RenderOptions{Command: "tuios", Socket: "curl"}},
		"no program":                      {claude, RenderOptions{}},
		"a status line Crush cannot use":  {crush, RenderOptions{Command: "tuios", StatusLine: true}},
		"an MCP server Crush cannot read": {crush, RenderOptions{Command: "tuios", MCP: true}},
	} {
		if _, err := tc.target.Render(env, tc.opts); err == nil {
			t.Errorf("%s: render gave no error", name)
		}
	}
}
