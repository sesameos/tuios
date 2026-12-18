// Package agentspawn is what every new agent dialog reads and decides before
// it starts an agent: the agents this machine knows, the git state of the
// folder, the branch a task suggests, the order agents and machines are
// offered in, and whether a refusal was about the task card. The TUI's
// sheet, guios and guios2 draw it each in their own way and share these
// rules, so the three cannot drift.
package agentspawn

import (
	"cmp"
	"context"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Gaurav-Gosain/tuios/internal/childproc"
	"github.com/Gaurav-Gosain/tuios/internal/gitstate"
	"github.com/Gaurav-Gosain/tuios/internal/harness"
	"github.com/Gaurav-Gosain/tuios/internal/session"
	"github.com/Gaurav-Gosain/tuios/internal/worktree"
)

// MaxAttempts is the most attempts one start makes.
const MaxAttempts = 8

// StartTimeout bounds a start-agent or fan call.
const StartTimeout = 5 * time.Minute

// MaxBranches is how many recent branches a folder offers as a base.
const MaxBranches = 30

// CoresMax caps the cores a machine is scored with.
const CoresMax = 256

// Common are the agents offered first when none runs or is installed.
var Common = []string{"claude-code", "codex", "gemini", "opencode"}

// Agent is an agent of the harness registry and whether its program is on
// this machine's PATH.
type Agent struct {
	ID, Cmd   string
	Installed bool
	Launch    harness.Launch
}

// ReadAgents lists the agents of the harness registry.
func ReadAgents() []Agent {
	reg, _ := harness.Load(harness.Dirs()...)
	if reg == nil {
		return nil
	}
	var out []Agent
	for _, id := range reg.IDs() {
		mf := reg.Lookup(id)
		c := mf.Command()
		_, err := exec.LookPath(c)
		out = append(out, Agent{ID: id, Cmd: c, Installed: err == nil, Launch: mf.Launch})
	}
	return out
}

// Folder is the git state of a folder: its repository, the root of the
// checkout, the branch it is on ("" when detached), the origin remote, how
// many files changed, and the most recent branches.
type Folder struct {
	Repo, Root, Head, Origin string
	Dirty                    int
	Branches                 []string
}

// ReadFolder reads the git state of folder. It runs git, so call it off the
// main thread. A folder in no repository is the zero Folder.
func ReadFolder(folder string) Folder {
	st, ok := gitstate.Read(folder)
	if !ok {
		return Folder{}
	}
	f := Folder{Repo: st.Repo, Root: st.Root, Head: st.Branch}
	if st.Detached {
		f.Head = ""
	}
	if d, ok := gitstate.ReadDirty(st.Root); ok {
		f.Dirty = d.Staged + d.Modified + d.Untracked
	}
	f.Origin, _ = worktree.OriginURL(folder)
	f.Branches = Branches(st.Root)
	return f
}

// Branches lists the most recent branches of the checkout at root, newest
// first: git branches, or jj bookmarks in a jj repository.
func Branches(root string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := childproc.Git(ctx, root, "for-each-ref", "--sort=-committerdate", "--count="+strconv.Itoa(MaxBranches),
		"--format=%(refname:short)", "refs/heads")
	if gitstate.Find(root).JJ {
		cmd = childproc.CommandContext(ctx, "jj", "--ignore-working-copy", "--no-pager", "--color=never", "log", "--no-graph",
			"-r", "latest(bookmarks(), "+strconv.Itoa(MaxBranches)+")", "-T", `local_bookmarks.map(|b| b.name()).join("\n") ++ "\n"`)
		cmd.Dir = root
	}
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	names := strings.Fields(string(out))
	return names[:min(len(names), MaxBranches)]
}

var stopWords = map[string]bool{
	"a": true, "an": true, "the": true, "to": true, "of": true, "and": true, "or": true, "for": true,
	"in": true, "on": true, "at": true, "with": true, "is": true, "are": true, "be": true, "it": true,
	"this": true, "that": true, "make": true, "please": true, "can": true, "you": true, "we": true, "i": true,
}

// TaskWords is the first n words of a task that say what it is: ASCII
// letters and digits, lower case, no stop word, none longer than 20.
func TaskWords(task string, n int) []string {
	var words []string
	for _, w := range strings.FieldsFunc(strings.ToLower(task), func(r rune) bool {
		return !(r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)))
	}) {
		if stopWords[w] || len(w) > 20 {
			continue
		}
		words = append(words, w)
		if len(words) == n {
			break
		}
	}
	return words
}

// BranchName is the branch a task suggests, "agent/" and three of its
// words, or "" for a task with none.
func BranchName(task string) string {
	if w := TaskWords(task, 3); len(w) > 0 {
		return "agent/" + strings.Join(w, "-")
	}
	return ""
}

// FreeBranch is name, or name with the first -2, -3, ... that have does not
// hold.
func FreeBranch(name string, have []string) string {
	if name == "" || !slices.Contains(have, name) {
		return name
	}
	for n := 2; n < 100; n++ {
		if c := name + "-" + strconv.Itoa(n); !slices.Contains(have, c) {
			return c
		}
	}
	return name
}

// Rank is what orders the agents a dialog offers.
type Rank struct {
	ID, Cmd   string
	Seen      int
	Installed bool
}

// CompareAgents orders agents: running ones first (more running first), then
// installed, then the common ones in their order, then by program name.
func CompareAgents(a, b Rank) int {
	tier := func(x Rank) int {
		switch {
		case x.Seen > 0:
			return 0
		case x.Installed:
			return 1
		case slices.Contains(Common, x.ID):
			return 2
		}
		return 3
	}
	common := func(x Rank) int {
		if i := slices.Index(Common, x.ID); i >= 0 {
			return i
		}
		return len(Common)
	}
	return cmp.Or(cmp.Compare(tier(a), tier(b)), cmp.Compare(b.Seen, a.Seen), cmp.Compare(common(a), common(b)), cmp.Compare(a.Cmd, b.Cmd))
}

// Machine is what orders the machines a dialog offers.
type Machine struct {
	Up, LoadOK     bool
	Cores, Working int
	Load           float64
}

// CompareMachines orders machines: up first, then the ones whose load is
// known, by free cores less half a core per working agent, else by fewer
// working agents.
func CompareMachines(a, b Machine) int {
	first := func(x bool) int {
		if x {
			return -1
		}
		return 1
	}
	score := func(x Machine) float64 {
		cores := float64(min(max(x.Cores, 1), CoresMax))
		free := 1 - min(max(x.Load/float64(max(x.Cores, 1)), 0), 1)
		return cores*free - 0.5*float64(x.Working)
	}
	switch {
	case a.Up != b.Up:
		return first(a.Up)
	case a.LoadOK != b.LoadOK:
		return first(a.LoadOK)
	case a.LoadOK:
		return cmp.Compare(score(b), score(a))
	}
	return cmp.Compare(a.Working, b.Working)
}

// LoadAvg is this machine's one-minute load, where /proc/loadavg has it.
func LoadAvg() (float64, bool) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, false
	}
	f, _, _ := strings.Cut(string(b), " ")
	v, err := strconv.ParseFloat(f, 64)
	return v, err == nil
}

// TaskRefused reports whether a start was refused for its task card
// parameters, so the dialog starts again without them.
func TaskRefused(err *session.VerbCallError) bool {
	if err == nil || err.Hint == nil {
		return false
	}
	switch err.Hint.Param {
	case "task", "task_session", "human_nonce":
		return true
	}
	return false
}
