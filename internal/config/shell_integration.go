package config

// ShellConfig is the [shell] table: what tuios does to the shells it starts
// in panes. The daemon reads it when it spawns a pane, so a change applies to
// the next pane.
type ShellConfig struct {
	// Integration is whether tuios turns on OSC 133 prompt marks in the bash
	// and zsh shells it starts: auto (the default) or off. tuios edits no
	// file of yours: it starts the shell so that it reads your startup files
	// and then the marks. See internal/shellinteg.
	Integration string `toml:"integration"`
	// Login starts the shell of each new pane as a login shell, as a
	// terminal does on macOS, so it reads the login files (.zprofile,
	// .bash_profile, .profile). Off by default. See shellinteg.Login.
	Login bool `toml:"login"`
	// Kind says which shell the pane shell is, for one whose file name does
	// not: auto (the default) goes by the name, bash or zsh says it.
	Kind string `toml:"kind"`
	// IntegrationDir is a folder that already holds this build's shell
	// integration scripts, as an absolute path such as a Nix store path. tuios
	// then writes none. Empty writes them under the state folder.
	IntegrationDir string `toml:"integration_dir"`
}

// ShellKindAuto and the named kinds are the accepted shell.kind values.
const (
	ShellKindAuto = "auto"
	ShellKindBash = "bash"
	ShellKindZsh  = "zsh"
)

// ShellKinds are the accepted shell.kind values.
var ShellKinds = []string{ShellKindAuto, ShellKindBash, ShellKindZsh}

// ShellKindOf is the kind a shell.kind value names: "" for auto, empty or any
// value that is not bash or zsh, which validation reports.
func ShellKindOf(kind string) string {
	switch kind {
	case ShellKindBash, ShellKindZsh:
		return kind
	}
	return ""
}

const (
	// ShellIntegrationAuto turns the marks on for a shell tuios knows how to
	// set up, and leaves any other shell alone.
	ShellIntegrationAuto = "auto"
	// ShellIntegrationOff starts every shell as it is.
	ShellIntegrationOff = "off"
)

// ShellIntegrationModes are the accepted shell.integration values.
var ShellIntegrationModes = []string{ShellIntegrationAuto, ShellIntegrationOff}

// ShellIntegrationOn reports whether mode turns the marks on. Empty, and any
// value that is not off, is auto: validation warns about a typo, and the
// default is the safe reading of one.
func ShellIntegrationOn(mode string) bool {
	return mode != ShellIntegrationOff
}
