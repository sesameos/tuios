package harness

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"tuios.dev/harness"
)

// ErrNoResume says a harness has no [resume] block, or is not known.
var ErrNoResume = errors.New("the harness has no resume command")

// ErrBadResumeID says a session id cannot be put into a resume command.
var ErrBadResumeID = errors.New("the session id cannot be typed safely")

// CanResume reports whether the harness has a resume command.
func (r *Registry) CanResume(id string) bool {
	m := r.Lookup(id)
	return m != nil && len(m.Resume.Args) > 0
}

func resumeCommand(m *harness.Manifest) []string {
	return append([]string{m.Command()}, m.Resume.Args...)
}

// RiskyFlags returns the flags of argv, a command ResumeArgv built for
// harness id, that turn off approvals or sandboxing (Resume.KeepRisky). nil
// for none.
func (r *Registry) RiskyFlags(id string, argv []string) []string {
	m := r.Lookup(id)
	if m == nil || len(m.Resume.KeepRisky) == 0 || len(argv) <= 1+len(m.Resume.Args) {
		return nil
	}
	return m.Resume.Risky(argv[1+len(m.Resume.Args):])
}

// Launched is what a resume reuses from the command line an agent was started
// with: the program it ran, when that is a path to this harness, and the flags
// its manifest keeps.
type Launched struct {
	// Program is argv[0] when it is an absolute path whose name the manifest
	// detects the harness by, such as a Nix store path a wrapper kept with
	// exec -a. Empty otherwise: a resume then runs the manifest's program.
	Program string
	// Flags are the flags of the command line the manifest keeps across a
	// resume (Resume.KeepFlags and KeepOptions).
	Flags []string
}

// LaunchedFrom reads Launched from argv, the command line a process of harness
// id was started with. The zero value for a harness that is not known.
//
// argv[0] is set by the process itself, so a program in the pane could name
// any binary there. It is kept only as a path to this harness: absolute, a
// valid program, and named as the manifest detects the harness. ResumeArgv
// checks it again, and that it is still a file, before it types it.
func (r *Registry) LaunchedFrom(id string, argv []string) Launched {
	m := r.Lookup(id)
	if m == nil {
		return Launched{}
	}
	l := Launched{Flags: m.Resume.Keep(argv)}
	if len(argv) > 0 && programOf(m, argv[0]) {
		l.Program = filepath.Clean(argv[0])
	}
	return l
}

func programOf(m *harness.Manifest, p string) bool {
	if !filepath.IsAbs(p) || !harness.ValidProgram(p) {
		return false
	}
	name := strings.ToLower(harness.BaseName(p))
	return slices.Contains(m.Detect.Argv0, name) || slices.Contains(m.Detect.Comm, name)
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// ResumeArgv builds the command that reopens conversation sessionID of harness
// id: the program l names when it is still a path to this harness and a file
// (a Nix store path is gone once collected), else the manifest's program, then
// the resume args, then the kept flags. The flags are read through the
// manifest's allow list again, so a list that changed since they were stored
// is the one that applies. It fails with ErrNoResume for a harness without a
// resume command and with ErrBadResumeID for an id ValidResumeSessionID
// refuses.
func (r *Registry) ResumeArgv(id, sessionID string, l Launched) ([]string, error) {
	m := r.Lookup(id)
	if m == nil || len(m.Resume.Args) == 0 {
		return nil, ErrNoResume
	}
	if !harness.ValidResumeSessionID(sessionID) {
		return nil, ErrBadResumeID
	}
	kept := m.Resume.Keep(l.Flags)
	command := resumeCommand(m)
	if l.Program != "" && programOf(m, l.Program) && isFile(l.Program) {
		command[0] = l.Program
	}
	out := make([]string, len(command), len(command)+len(kept))
	for i, tok := range command {
		out[i] = strings.ReplaceAll(tok, harness.ResumePlaceholder, sessionID)
	}
	return append(out, kept...), nil
}

// ResumeCommandLine is argv as it is typed into a shell. Every token passed
// the checks above, so joining with spaces is the whole of the quoting.
func ResumeCommandLine(argv []string) string {
	return strings.Join(argv, " ")
}

// ResumedSessionID is the conversation a process of harness id was told to
// resume on its command line argv, read through the manifest's own [resume]
// argv: the token after the flag that comes before {session_id}
// ("--resume ID"), or the rest of a token that starts as the manifest's
// does ("--resume=ID"). ok is false for a fresh start, a harness without a
// resume command, or one that is not known. It is how the daemon knows
// which transcript a resumed agent writes to without a hook: the one with
// that session id, though its first record predates the process.
func (r *Registry) ResumedSessionID(id string, argv []string) (string, bool) {
	m := r.Lookup(id)
	if m == nil || len(m.Resume.Args) == 0 {
		return "", false
	}
	command := resumeCommand(m)
	for i, tok := range command {
		at := strings.Index(tok, "{session_id}")
		if at < 0 {
			continue
		}
		if at > 0 {
			prefix := tok[:at]
			for _, a := range argv {
				if v, ok := strings.CutPrefix(a, prefix); ok && v != "" {
					return v, true
				}
			}
			return "", false
		}
		if i == 0 {
			return "", false
		}
		flag := command[i-1]
		for j := 0; j+1 < len(argv); j++ {
			if argv[j] == flag && argv[j+1] != "" && !strings.HasPrefix(argv[j+1], "-") {
				return argv[j+1], true
			}
		}
		return "", false
	}
	return "", false
}

// Continues reports whether argv, the command line of a process of harness
// id, starts it on its most recent conversation in the folder without naming
// one: a token is one of the manifest's [resume] continue flags. false for a
// harness that lists none, or is not known.
func (r *Registry) Continues(id string, argv []string) bool {
	m := r.Lookup(id)
	if m == nil || len(m.Resume.Continue) == 0 {
		return false
	}
	for _, a := range argv {
		if slices.Contains(m.Resume.Continue, a) {
			return true
		}
	}
	return false
}
