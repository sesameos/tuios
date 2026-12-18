package integration

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Gaurav-Gosain/tuios/internal/config"
	"github.com/Gaurav-Gosain/tuios/internal/jsonx"
)

func renderedContent(t *testing.T, r Rendered, path string) string {
	t.Helper()
	for _, f := range r.Files {
		if f.Path != path {
			continue
		}
		if f.Format == RenderJSON {
			return string(f.Content)
		}
		var text string
		if err := jsonx.Unmarshal(f.Content, &text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	t.Fatalf("render has no %s", path)
	return ""
}

// TestDeclaredSourcesReadAsInstalled: a Claude Code integration delivered
// only where [agents.integrations.claude-code] declares it, as a Nix module
// places it (hooks and status line in a settings file of its own, the MCP
// server in a plugin's .mcp.json, the skill in a skills catalog), reads as
// installed and current, with nothing at the paths install writes.
func TestDeclaredSourcesReadAsInstalled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook commands are sh")
	}
	env := renderEnv(t)
	target, _ := LookupTarget(ClaudeCode)
	if err := os.MkdirAll(target.ConfigDir(env), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := target.Render(env, RenderOptions{Command: "/opt/tuios/bin/tuios", MCP: true, StatusLine: true})
	if err != nil {
		t.Fatal(err)
	}
	store := t.TempDir()
	settings := filepath.Join(store, "settings.json")
	mcp := filepath.Join(store, "plugin", ".mcp.json")
	skills := filepath.Join(store, "skills")
	writeFile(t, settings, renderedContent(t, r, "settings.json"))
	writeFile(t, mcp, renderedContent(t, r, ".claude.json"))
	writeFile(t, filepath.Join(skills, "tuios", "SKILL.md"), renderedContent(t, r, "skills/tuios/SKILL.md"))

	before := target.Status(env, "/opt/tuios/bin/tuios")
	if before.Installed || before.MCP.Installed || before.Skill.Installed || before.StatusLine.Installed {
		t.Fatalf("with nothing declared, a delivery outside the install paths reads as installed: %+v", before)
	}

	env.Sources = func(id string) config.IntegrationSources {
		if id != ClaudeCode {
			return config.IntegrationSources{}
		}
		return config.IntegrationSources{Settings: []string{settings}, MCP: []string{mcp}, Skills: []string{skills}}
	}
	st := target.Status(env, "/opt/tuios/bin/tuios")
	if !st.Installed || !st.Current || st.Path != settings {
		t.Errorf("hooks: installed %v, current %v, path %s, differs %v", st.Installed, st.Current, st.Path, st.Differs)
	}
	if st.MCP == nil || !st.MCP.Current || st.MCP.Path != mcp {
		t.Errorf("mcp: %+v", st.MCP)
	}
	if st.StatusLine == nil || !st.StatusLine.Current {
		t.Errorf("status line: %+v", st.StatusLine)
	}
	if st.Skill == nil || !st.Skill.Current || st.Skill.Path != filepath.Join(skills, "tuios", "SKILL.md") {
		t.Errorf("skill: %+v", st.Skill)
	}
}

// TestOpenCodeMCPServersTable: an OpenCode V2 configuration keeps its servers
// under mcp.servers, and the tuios entry there reads as installed and current.
func TestOpenCodeMCPServersTable(t *testing.T) {
	env := renderEnv(t)
	target, _ := LookupTarget(OpenCode)
	path := filepath.Join(t.TempDir(), "opencode.json")
	writeFile(t, path, `{"mcp":{"servers":{"tuios":{"type":"local","command":["/opt/tuios/bin/tuios","mcp","--integration","1"],"disabled":false}}}}`)
	env.Sources = func(string) config.IntegrationSources { return config.IntegrationSources{MCP: []string{path}} }
	st := target.MCPState(env, "/opt/tuios/bin/tuios")
	if !st.Installed || !st.Current || st.Path != path {
		t.Errorf("mcp.servers.tuios: %+v", st)
	}
}

// TestDeclaredConfigDir: an absolute config_dir replaces the directory the
// environment names, for status and for install. A path relative to the home
// folder or the working directory is ignored, so a declaration resolves the
// same way for every user and every directory.
func TestDeclaredConfigDir(t *testing.T) {
	env := renderEnv(t)
	target, _ := LookupTarget(Codex)
	fallback := target.ConfigDir(env)
	for dir, want := range map[string]string{
		"/nix/store/x-codex-config": "/nix/store/x-codex-config",
		"~/declared/codex":          fallback,
		"declared/codex":            fallback,
	} {
		env.Sources = func(string) config.IntegrationSources { return config.IntegrationSources{ConfigDir: dir} }
		if got := target.ConfigDir(env); got != want {
			t.Errorf("config_dir %q: ConfigDir = %s, want %s", dir, got, want)
		}
	}
}

// TestIntegrationSourcesByIDTakesAliases: a table named by a harness alias
// applies to the harness, and a name that is no harness is dropped.
func TestIntegrationSourcesByIDTakesAliases(t *testing.T) {
	got := IntegrationSourcesByID(map[string]config.IntegrationSources{
		"claude":       {ConfigDir: "/a"},
		"no-such-tool": {ConfigDir: "/b"},
	})
	if len(got) != 1 || got[ClaudeCode].ConfigDir != "/a" {
		t.Errorf("IntegrationSourcesByID = %+v", got)
	}
}
