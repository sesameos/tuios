package integration

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
	"github.com/Gaurav-Gosain/tuios/internal/jsonx"
	"github.com/Gaurav-Gosain/tuios/internal/pathroot"
)

// OmarchyID is the name integration install, status and uninstall take for
// Omarchy.
const OmarchyID = "omarchy"

// OmarchyPluginID is the id of the bar widget plugin.
const OmarchyPluginID = "tuios.agents"

const (
	omarchyAssets     = "assets/omarchy/tuios.agents/"
	omarchyMenuScript = "tuios-menu"
	omarchyWidgetMark = "// tuios agents in the Omarchy bar."
	omarchyMenuMarker = "// tuios integration: the next line is the tuios row"
	omarchyMenuGlyph  = "\uf120"
)

// OmarchyRunner runs a program found on PATH, omarchy-shell or omarchy, and
// returns its output. A nil runner means omarchy-shell is not there.
type OmarchyRunner func(name string, args ...string) (string, error)

// OmarchyDir is the Omarchy config folder.
func OmarchyDir(env Env) string { return filepath.Join(env.Home, ".config", "omarchy") }

// OmarchyPluginDir is the folder of the bar widget plugin.
func OmarchyPluginDir(env Env) string {
	return filepath.Join(OmarchyDir(env), "plugins", OmarchyPluginID)
}

// OmarchyMenuPath is the person's menu extension file.
func OmarchyMenuPath(env Env) string {
	return filepath.Join(OmarchyDir(env), "extensions", "omarchy-menu.jsonc")
}

func omarchyFiles(dir, tuios string) map[string][]byte {
	a := assets()
	word := func(s string) []byte { b, _ := jsonx.Marshal(s); return b }
	manifest := bytes.Replace(a[omarchyAssets+"manifest.json"], []byte(`"command": "tuios"`), append([]byte(`"command": `), word(tuios)...), 1)
	manifest = bytes.Replace(manifest, []byte(`"defaultValue": "tuios"`), append([]byte(`"defaultValue": `), word(tuios)...), 1)
	manifest = bytes.Replace(manifest, []byte(`"menu": "tuios-menu"`), append([]byte(`"menu": `), word(filepath.Join(dir, omarchyMenuScript))...), 1)
	return map[string][]byte{
		"manifest.json":   manifest,
		"Widget.qml":      a[omarchyAssets+"Widget.qml"],
		omarchyMenuScript: bytes.Replace(a[omarchyAssets+omarchyMenuScript], []byte("\ntuios=tuios\n"), []byte("\ntuios="+shellWord(tuios)+"\n"), 1),
	}
}

func omarchyMenuRow(dir string) string {
	b, _ := jsonx.Marshal(struct {
		Icon        string `json:"icon"`
		Label       string `json:"label"`
		Description string `json:"description"`
		Action      string `json:"action"`
	}{omarchyMenuGlyph, "tuios", "Agents that need you, the inbox and your sessions", shellWord(filepath.Join(dir, omarchyMenuScript))})
	return `"tuios": ` + string(b) + ","
}

func omarchyManifestCommand(dir string) string {
	data, err := readOptional(filepath.Join(dir, "manifest.json"))
	if err != nil || data == nil {
		return ""
	}
	var m struct {
		BarWidget struct {
			Defaults struct {
				Command string `json:"command"`
			} `json:"defaults"`
		} `json:"barWidget"`
	}
	if jsonx.Unmarshal(data, &m) != nil {
		return ""
	}
	return m.BarWidget.Defaults.Command
}

func omarchyDeclared(env Env) (string, bool) {
	real, err := filepath.EvalSymlinks(OmarchyPluginDir(env))
	if err != nil {
		return "", false
	}
	if fi, err := os.Stat(real); err != nil || !fi.IsDir() || pathroot.CanCreateIn(real) {
		return "", false
	}
	return real, true
}

func refuseDeclaredOmarchy(env Env) error {
	if real, ok := omarchyDeclared(env); ok {
		return errfmt.Errorf("%s is %s, a folder tuios cannot write, so the configuration that placed it owns the widget. Omarchy's files were left as they are; change that configuration instead", OmarchyPluginDir(env), real)
	}
	return nil
}

// OmarchyStatus is what integration status says about Omarchy.
type OmarchyStatus struct {
	Dir, Plugin, Menu string
	// Installed says Omarchy's config folder is there.
	Installed bool
	// Declared says the plugin folder resolves to a folder tuios cannot
	// write, such as a Nix store path a configuration linked there; Source is
	// that folder, and Command the tuios its manifest names.
	Declared        bool
	Source, Command string
	// PluginState is missing, current, older or foreign.
	PluginState string
	// MenuRow is marked (install's row), by_hand (a tuios row of the
	// person's own) or missing.
	MenuRow string
}

// OmarchyResult is what install or uninstall did, as lines a person reads.
type OmarchyResult struct {
	Notes []string
}

func omarchyPluginState(dir, tuios string) (string, error) {
	if _, err := os.Stat(dir); err != nil {
		return "missing", nil
	}
	state := "current"
	for name, want := range omarchyFiles(dir, tuios) {
		have, err := readOptional(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		if name == "Widget.qml" && !bytes.Contains(have, []byte(omarchyWidgetMark)) {
			return "foreign", nil
		}
		if !bytes.Equal(have, want) {
			state = "older"
		}
	}
	return state, nil
}

func omarchyMenuState(data []byte) string {
	lines := strings.Split(string(data), "\n")
	for _, l := range lines {
		if strings.TrimSpace(l) == omarchyMenuMarker {
			return "marked"
		}
	}
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), `"tuios":`) {
			return "by_hand"
		}
	}
	return "missing"
}

func withoutOmarchyRow(data []byte) []byte {
	if data == nil {
		return nil
	}
	lines := strings.SplitAfter(string(data), "\n")
	var kept []string
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == omarchyMenuMarker {
			if i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), `"tuios":`) {
				i++
			}
			continue
		}
		kept = append(kept, lines[i])
	}
	return []byte(strings.Join(kept, ""))
}

func withOmarchyRow(data []byte, dir string) ([]byte, error) {
	row := "  " + omarchyMenuMarker + "\n  " + omarchyMenuRow(dir) + "\n"
	if strings.TrimSpace(string(data)) == "" || omarchyEmptyMenu(data) {
		return []byte("{\n" + row + "}\n"), nil
	}
	lines := strings.SplitAfter(string(data), "\n")
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "//") {
			continue
		}
		if t != "{" {
			return nil, errors.New("its first line that is not a comment is not a lone {")
		}
		if !strings.HasSuffix(l, "\n") {
			lines[i] = l + "\n"
		}
		out := strings.Join(lines[:i+1], "") + row + strings.Join(lines[i+1:], "")
		return []byte(out), nil
	}
	return nil, errors.New("it holds no JSON object")
}

// OmarchyInstall writes the plugin folder, adds the menu row, and has the
// shell load and turn on the widget. force replaces a plugin folder that is
// not one tuios wrote. A declared plugin folder (OmarchyStatus.Declared) is
// refused, and nothing is written.
func OmarchyInstall(env Env, tuios string, run OmarchyRunner, force bool) (OmarchyResult, error) {
	var res OmarchyResult
	if err := refuseDeclaredOmarchy(env); err != nil {
		return res, err
	}
	if fi, err := os.Stat(OmarchyDir(env)); err != nil || !fi.IsDir() {
		return res, errfmt.Errorf("omarchy is not set up here: %s is missing. Install Omarchy 4, then run this again", OmarchyDir(env))
	}
	dir := OmarchyPluginDir(env)
	state, err := omarchyPluginState(dir, tuios)
	if err != nil {
		return res, err
	}
	switch state {
	case "foreign":
		if !force {
			return res, errfmt.Errorf("%s holds a plugin tuios did not write, so it was left as it is. Run with --force to replace it", dir)
		}
		fallthrough
	case "missing", "older":
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return res, errfmt.Errorf("failed to make %s: %w", dir, err)
		}
		for name, data := range omarchyFiles(dir, tuios) {
			path := filepath.Join(dir, name)
			have, err := readOptional(path)
			if err != nil {
				return res, err
			}
			if err := writeAtomic(path, have, data); err != nil {
				return res, err
			}
		}
		if err := os.Chmod(filepath.Join(dir, omarchyMenuScript), 0o755); err != nil { //nolint:gosec // the menu script runs
			return res, err
		}
		res.Notes = append(res.Notes, "Wrote the tuios agents widget to "+dir+".")
	case "current":
		res.Notes = append(res.Notes, "The tuios agents widget in "+dir+" is current.")
	}

	note := "Turned on the tuios agents widget in the Omarchy bar."
	if run == nil {
		err = errors.New("omarchy-shell is not on PATH")
	} else if _, err = run("omarchy-shell", "shell", "rescanPlugins"); err == nil {
		_, err = run("omarchy", "plugin", "enable", OmarchyPluginID, "--yes")
	}
	if err != nil {
		note = "The widget is not on yet" + rexErr(err) + ". Run omarchy-shell shell rescanPlugins, then omarchy plugin enable " + OmarchyPluginID + "."
	}
	res.Notes = append(res.Notes, note)

	menu := OmarchyMenuPath(env)
	have, err := readOptional(menu)
	if err != nil {
		return res, err
	}
	if omarchyMenuState(have) == "by_hand" {
		res.Notes = append(res.Notes, menu+" already has a tuios row of your own, so it was left as it is.")
	} else {
		out, err := withOmarchyRow(withoutOmarchyRow(have), dir)
		if err != nil {
			return res, errfmt.Errorf("%s was left as it is: %w", menu, err)
		}
		if !bytes.Equal(out, have) {
			if err := os.MkdirAll(filepath.Dir(menu), 0o750); err != nil {
				return res, errfmt.Errorf("failed to make %s: %w", filepath.Dir(menu), err)
			}
			if err := writeAtomic(menu, have, out); err != nil {
				return res, err
			}
			res.Notes = append(res.Notes, "Added the tuios row to "+menu+". The Omarchy menu reads the file again by itself.")
		}
	}

	return res, nil
}

// OmarchyUninstall turns the widget off, removes the plugin folder tuios
// wrote and the marked menu row. A plugin or row of the person's own stays. A
// declared plugin folder is refused, and nothing is changed.
func OmarchyUninstall(env Env, tuios string, run OmarchyRunner) (OmarchyResult, error) {
	var res OmarchyResult
	if err := refuseDeclaredOmarchy(env); err != nil {
		return res, err
	}
	state, err := omarchyPluginState(OmarchyPluginDir(env), tuios)
	if err != nil {
		return res, err
	}
	switch state {
	case "current", "older":
		if run != nil {
			if _, err := run("omarchy", "plugin", "disable", OmarchyPluginID, "--yes"); err != nil {
				res.Notes = append(res.Notes, "Omarchy did not turn off the widget"+rexErr(err)+".")
			}
		}
		if err := os.RemoveAll(OmarchyPluginDir(env)); err != nil {
			return res, errfmt.Errorf("failed to remove %s: %w", OmarchyPluginDir(env), err)
		}
		res.Notes = append(res.Notes, "Removed "+OmarchyPluginDir(env)+".")
		if run != nil {
			_, _ = run("omarchy-shell", "shell", "rescanPlugins")
		}
	case "foreign":
		res.Notes = append(res.Notes, OmarchyPluginDir(env)+" holds a plugin tuios did not write, so it was left in place.")
	}
	menu := OmarchyMenuPath(env)
	have, err := readOptional(menu)
	if err != nil {
		return res, err
	}
	if out := withoutOmarchyRow(have); have != nil && !bytes.Equal(out, have) {
		backup, _ := readOptional(menu + BackupSuffix)
		if backup != nil && omarchyEmptyMenu(out) && omarchyEmptyMenu(backup) {
			out = backup
		}
		if backup == nil && omarchyEmptyMenu(out) {
			err = os.Remove(menu)
		} else {
			err = writeAtomic(menu, have, out)
		}
		if err != nil {
			return res, err
		}
		if backup != nil && bytes.Equal(out, backup) {
			_ = os.Remove(menu + BackupSuffix)
		}
		res.Notes = append(res.Notes, "Removed the tuios row from "+menu+".")
	}
	return res, nil
}

func omarchyEmptyMenu(data []byte) bool {
	return strings.Join(strings.Fields(string(data)), "") == "{}"
}

// OmarchyStatusOf reports the plugin folder and the menu row. A declared
// plugin folder is judged against what this build renders for that folder
// running the tuios its manifest names.
func OmarchyStatusOf(env Env, tuios string) (OmarchyStatus, error) {
	st := OmarchyStatus{Dir: OmarchyDir(env), Plugin: OmarchyPluginDir(env), Menu: OmarchyMenuPath(env)}
	if fi, err := os.Stat(st.Dir); err == nil && fi.IsDir() {
		st.Installed = true
	}
	dir := st.Plugin
	if real, ok := omarchyDeclared(env); ok {
		st.Declared, st.Source, st.Command = true, real, omarchyManifestCommand(real)
		dir, tuios = real, st.Command
	}
	state, err := omarchyPluginState(dir, tuios)
	if err != nil {
		return st, err
	}
	st.PluginState = state
	have, err := readOptional(st.Menu)
	if err != nil {
		return st, err
	}
	st.MenuRow = omarchyMenuState(have)
	return st, nil
}
