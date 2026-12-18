// Package selfbin names the tuios binary for a command that runs after this
// process: a service unit, a forced ssh command, a launcher, a program resume.
// Such a name must still run tuios after an upgrade, so it is not the running
// executable when a stable name for the same file exists.
package selfbin

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Gaurav-Gosain/tuios/internal/config"
	"github.com/Gaurav-Gosain/tuios/internal/envvars"
	"github.com/Gaurav-Gosain/tuios/internal/pathroot"
)

// Path is a name for this tuios.
type Path struct {
	// Path is absolute.
	Path string
	// Declared is set when [daemon] binary or the wrapper that started this
	// tuios named it.
	Declared bool
	// OnPath is set when it is the tuios on PATH, as PATH names it.
	OnPath bool
	// Versioned is set when the path names one build that an upgrade
	// replaces with a new path: a Nix store path or a Homebrew Cellar path.
	Versioned bool
}

// Inputs are what Resolve reads, so the rule can be tested without a
// filesystem of its own.
type Inputs struct {
	// Declared is [daemon] binary, or "".
	Declared string
	// Wrapper and Wrapped are TUIOS_WRAPPER and TUIOS_WRAPPED: a wrapper
	// program, such as the one the Nix flake's lib.configure builds, names
	// itself and the binary it runs. A process sees only the binary, so the
	// wrapper is the name of this tuios with its settings. The pair counts only
	// when Wrapped is the running executable: a pane inherits the pair, and a
	// different tuios started there is not that wrapper's.
	Wrapper, Wrapped string
	// Executable is the running executable's path.
	Executable string
	// LookPath finds tuios on PATH.
	LookPath func(string) (string, error)
	// SameFile reports whether two paths name one file.
	SameFile func(a, b string) bool
}

// Stable is the name for this tuios that a later command should run:
// [daemon] binary when the config declares one, else the wrapper that started
// this tuios when one declares itself, else the tuios on PATH when it is this
// file, as PATH names it, else the running executable.
func Stable() (Path, error) {
	exe, err := os.Executable()
	if err != nil {
		return Path{}, err
	}
	return Resolve(Inputs{
		Declared:   config.DeclaredDaemonBinary(),
		Wrapper:    os.Getenv(envvars.Wrapper),
		Wrapped:    os.Getenv(envvars.Wrapped),
		Executable: exe,
		LookPath:   exec.LookPath,
		SameFile:   SameFile,
	})
}

// Command is Stable's path, or "tuios" when there is none, for a command
// line another program runs later.
func Command() string {
	if p, err := Stable(); err == nil {
		return p.Path
	}
	return "tuios"
}

// Program is the program another tool's configuration names to run tuios,
// such as a harness hook or an MCP server entry: [daemon] binary when the
// config declares one, so the hooks, the MCP server and the daemon run one
// build, else "tuios", which that tool finds on its own PATH when it runs.
func Program() string {
	if d := config.DeclaredDaemonBinary(); d != "" {
		return d
	}
	return "tuios"
}

// Running is the running executable, or "tuios" when its path is not known,
// for a child this process starts now. A child started now runs the same
// build as its parent, which the stable name does not promise.
func Running() string {
	if exe, err := os.Executable(); err == nil {
		return exe
	}
	return "tuios"
}

// Resolve applies the rule Stable describes to in.
func Resolve(in Inputs) (Path, error) {
	if in.Declared != "" {
		if !filepath.IsAbs(in.Declared) {
			return Path{}, errors.New("[daemon] binary " + in.Declared + " is not an absolute path")
		}
		return Path{Path: filepath.Clean(in.Declared), Declared: true, Versioned: Versioned(in.Declared)}, nil
	}
	if in.Executable == "" {
		return Path{}, errors.New("the path of the running tuios is not known")
	}
	exe := strings.TrimSuffix(in.Executable, " (deleted)")
	if in.Wrapper != "" && in.Wrapped != "" && in.SameFile != nil && in.SameFile(in.Wrapped, exe) {
		if !filepath.IsAbs(in.Wrapper) {
			return Path{}, errors.New(envvars.Wrapper + " " + in.Wrapper + " is not an absolute path")
		}
		return Path{Path: filepath.Clean(in.Wrapper), Declared: true, Versioned: Versioned(in.Wrapper)}, nil
	}
	if in.LookPath != nil && in.SameFile != nil {
		if found, err := in.LookPath("tuios"); err == nil {
			if abs, err := filepath.Abs(found); err == nil && in.SameFile(abs, exe) {
				return Path{Path: abs, OnPath: true, Versioned: Versioned(abs)}, nil
			}
		}
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		return Path{}, err
	}
	return Path{Path: abs, Versioned: Versioned(abs)}, nil
}

// Versioned reports whether p names one build that an upgrade replaces with
// another path, so a command that keeps p stops working after the old build
// is collected.
func Versioned(p string) bool {
	p = filepath.ToSlash(p)
	return strings.HasPrefix(p, "/nix/store/") || strings.Contains(p, "/Cellar/") || strings.Contains(p, "/Caskroom/")
}

// SameFile is pathroot.SameFile.
func SameFile(a, b string) bool { return pathroot.SameFile(a, b) }
