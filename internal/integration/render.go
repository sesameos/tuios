package integration

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
	"github.com/Gaurav-Gosain/tuios/internal/jsonx"
)

// RenderOptions are the choices install takes from its flags and from the
// machine. Render takes every one of them as given and probes nothing, so its
// output is the same wherever it runs.
type RenderOptions struct {
	// Command is the program the entries run, as install's --command.
	Command string
	// Socket is the tool the hook commands forward events through: "" for
	// none, SocketNC or SocketSocat by name, or an absolute path to one of
	// them, which the hook runs whatever PATH it gets. Install detects a tool
	// by name (DetectHookSocket); status judges a pinned one by running it.
	Socket     string
	MCP        bool
	MCPWrite   bool
	StatusLine bool
	Then       string
	NoSkill    bool
}

// Rendered is what install writes for one harness, or for rex or omarchy, as
// data.
type Rendered struct {
	Harness string         `json:"harness"`
	Version int            `json:"version,omitempty"`
	Files   []RenderedFile `json:"files"`
}

// The formats of a RenderedFile.
const (
	// RenderJSON is a JSON object install merges into the file: the keys it
	// sets, with every other key of the file kept as it is.
	RenderJSON = "json"
	// RenderFile is a whole file install owns.
	RenderFile = "file"
	// RenderBlock is a marked block install appends to the file's own text.
	RenderBlock = "block"
	// RenderYAML is a YAML document install merges into the file.
	RenderYAML = "yaml"
	// RenderLine is a marked line install appends to the file's own text.
	RenderLine = "line"
	// RenderJSONC is a JSONC object, with its marker comment, whose entries
	// install inserts after the file's opening brace.
	RenderJSONC = "jsonc"
)

// The anchors a RenderedFile's path is relative to.
const (
	// AnchorConfig is the harness's configuration directory (Target.ConfigDir).
	AnchorConfig = "config"
	// AnchorHome is the home directory.
	AnchorHome = "home"
	// AnchorRex is the folder of Rex's init.lua (RexConfigPath).
	AnchorRex = "rex"
	// AnchorOmarchyPlugin is the folder of the Omarchy bar widget plugin:
	// OmarchyPluginDir, or the folder render was given, which the manifest
	// names for its menu script.
	AnchorOmarchyPlugin = "omarchy-plugin"
)

// RenderedFile is one file install writes or edits. Content is the JSON
// object for RenderJSON and the text for the other formats. Executable says
// install makes the file executable.
type RenderedFile struct {
	Anchor     string          `json:"anchor"`
	Path       string          `json:"path"`
	Format     string          `json:"format"`
	Executable bool            `json:"executable,omitempty"`
	Content    json.RawMessage `json:"content"`
}

// RenderRex returns what RexInstall writes into a Rex config that has neither
// file yet: tuios.lua beside init.lua, and the marked require line, the
// backend one when backend is set. Rex's config check and reload, which
// install runs after writing, are for whoever places the files.
func RenderRex(env Env, backend bool) Rendered {
	line := rexRequireLine
	if backend {
		line = rexBackendLine
	}
	return Rendered{
		Harness: RexID,
		Version: rexLuaVersion(RexLua()),
		Files: []RenderedFile{
			{Anchor: AnchorRex, Path: "tuios.lua", Format: RenderFile, Content: jsonOrText(RenderFile, RexLua())},
			{Anchor: AnchorRex, Path: filepath.Base(RexConfigPath(env)), Format: RenderLine, Content: jsonOrText(RenderLine, []byte(line+"\n"))},
		},
	}
}

// RenderOmarchy returns what OmarchyInstall writes: the bar widget plugin's
// files, running tuios, and the menu file with only the tuios row. dir is the
// folder the plugin is placed in, empty for OmarchyPluginDir; a declarative
// configuration that builds the plugin into a folder of its own, linked at
// OmarchyPluginDir, names that folder, since the manifest and the menu row
// name the menu script by its full path. Turning the widget on is for whoever
// places the files.
func RenderOmarchy(env Env, tuios, dir string) (Rendered, error) {
	out := Rendered{Harness: OmarchyID}
	if dir == "" {
		dir = OmarchyPluginDir(env)
	}
	if !filepath.IsAbs(dir) {
		return out, errfmt.Errorf("the plugin folder %q is not an absolute path", dir)
	}
	dir = filepath.Clean(dir)
	files := omarchyFiles(dir, tuios)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		out.Files = append(out.Files, RenderedFile{
			Anchor: AnchorOmarchyPlugin, Path: name, Format: RenderFile,
			Executable: name == omarchyMenuScript, Content: jsonOrText(RenderFile, files[name]),
		})
	}
	menu, err := withOmarchyRow(nil, dir)
	if err != nil {
		return out, err
	}
	rel, err := filepath.Rel(env.Home, OmarchyMenuPath(env))
	if err != nil {
		return out, err
	}
	out.Files = append(out.Files, RenderedFile{Anchor: AnchorHome, Path: filepath.ToSlash(rel), Format: RenderJSONC, Content: jsonOrText(RenderJSONC, menu)})
	return out, nil
}

// Render returns what Install, InstallMCP, InstallStatusLine and InstallSkill
// write for this harness into files that do not exist yet, without reading or
// writing any file. A declarative configuration (a Nix module, a provisioning
// tool) places the result itself; status then reads it as current, since the
// entries are the ones install writes. env resolves where each file goes.
func (t *Target) Render(env Env, o RenderOptions) (Rendered, error) {
	out := Rendered{Harness: t.ID, Version: t.Version}
	if o.Socket != "" && SocketKind(o.Socket) == "" {
		return out, errfmt.Errorf("socket %q: want none, %s, %s, or an absolute path to one of them", o.Socket, SocketNC, SocketSocat)
	}
	if o.Command == "" {
		return out, errfmt.Errorf("render needs the program the entries run")
	}
	if o.MCPWrite {
		o.MCP = true
	}
	if o.Then != "" {
		o.StatusLine = true
	}
	if o.StatusLine && !t.SupportsStatusLine() {
		return out, errfmt.Errorf("%s has no status line command tuios can feed from. Only Claude Code does", t.Name)
	}
	if o.MCP && !t.SupportsMCP() {
		return out, errfmt.Errorf("tuios cannot register an MCP server with %s. It can with %s", t.Name, strings.Join(MCPHarnessIDs(), ", "))
	}
	run := Runner{Program: o.Command, Socket: o.Socket}
	byPath := map[string]int{}
	add := func(abs, format string, content []byte) error {
		anchor, rel, err := anchorOf(t, env, abs)
		if err != nil {
			return err
		}
		if i, ok := byPath[abs]; ok {
			out.Files[i].Content = jsonOrText(format, content)
			return nil
		}
		byPath[abs] = len(out.Files)
		out.Files = append(out.Files, RenderedFile{Anchor: anchor, Path: rel, Format: format, Content: jsonOrText(format, content)})
		return nil
	}
	contents := map[string][]byte{}
	for _, f := range t.files(env) {
		abs := filepath.Join(t.ConfigDir(env), f.file)
		data, _, _, err := f.format.apply(t, nil, run, true)
		if err != nil {
			return out, errfmt.Errorf("%s: %w", f.file, err)
		}
		contents[abs] = data
		if err := add(abs, renderFormat(f.format), data); err != nil {
			return out, err
		}
	}
	if o.StatusLine {
		abs := t.Path(env)
		data, err := editStatusLine(abs, contents[abs], run, o.Then, true)
		if err != nil {
			return out, err
		}
		contents[abs] = data
		if err := add(abs, RenderJSON, data); err != nil {
			return out, err
		}
	}
	if o.MCP {
		m := mcpTargets[t.ID]
		abs := m.path(t, env)
		var data []byte
		var err error
		format := RenderJSON
		switch m.shape {
		case mcpCodexTOML:
			data, err = editMCPTOML(contents[abs], o.Command, o.MCPWrite, true)
			format = RenderBlock
		case mcpVibeTOML:
			data, err = editMCPVibeTOML(contents[abs], o.Command, o.MCPWrite, true)
			format = RenderBlock
		default:
			data, err = editMCPJSON(m.shape, contents[abs], o.Command, o.MCPWrite, true)
		}
		if err != nil {
			return out, err
		}
		contents[abs] = data
		if err := add(abs, format, data); err != nil {
			return out, err
		}
	}
	if !o.NoSkill && t.SupportsSkill() {
		if err := add(t.SkillPath(env), RenderFile, SkillStub()); err != nil {
			return out, err
		}
	}
	return out, nil
}

func renderFormat(f fileFormat) string {
	switch f.(type) {
	case ownedFile:
		return RenderFile
	case tomlBlock:
		return RenderBlock
	case yamlListItem:
		return RenderYAML
	}
	return RenderJSON
}

func jsonOrText(format string, data []byte) json.RawMessage {
	if format == RenderJSON {
		return json.RawMessage(data)
	}
	text, _ := jsonx.Marshal(string(data))
	return text
}

func anchorOf(t *Target, env Env, abs string) (string, string, error) {
	for _, a := range []struct{ name, dir string }{{AnchorConfig, t.ConfigDir(env)}, {AnchorHome, env.Home}} {
		if a.dir == "" {
			continue
		}
		if rel, err := filepath.Rel(a.dir, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return a.name, filepath.ToSlash(rel), nil
		}
	}
	return "", "", errfmt.Errorf("%s is under neither the configuration directory nor the home directory", abs)
}
