package agentspawn

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Gaurav-Gosain/tuios/internal/session"
)

// TestBranchNameTakesWordsThatSay: the branch a task suggests skips stop
// words, non-ASCII and overlong words, and is free of the branches a folder
// already has.
//
// Negative control: without the stop words, "fix the login" is agent/fix-the-login.
func TestBranchNameTakesWordsThatSay(t *testing.T) {
	for task, want := range map[string]string{
		"Please fix the login page for me": "agent/fix-login-page",
		"café ünïcode build":               "agent/caf-n-code",
		"the a an":                         "",
	} {
		if got := BranchName(task); got != want {
			t.Errorf("BranchName(%q) = %q, want %q", task, got, want)
		}
	}
	if got := FreeBranch("agent/x", []string{"agent/x", "agent/x-2"}); got != "agent/x-3" {
		t.Errorf("FreeBranch = %q, want agent/x-3", got)
	}
}

// TestOrderIsOneRule: agents and machines are ordered by one rule for every
// dialog.
//
// Negative control: with seen ignored, the running agent is not first.
func TestOrderIsOneRule(t *testing.T) {
	ranks := []Rank{
		{ID: "zz", Cmd: "zz"},
		{ID: "codex", Cmd: "codex"},
		{ID: "aider", Cmd: "aider", Installed: true},
		{ID: "gemini", Cmd: "gemini", Seen: 2},
	}
	slices.SortStableFunc(ranks, CompareAgents)
	var got []string
	for _, r := range ranks {
		got = append(got, r.ID)
	}
	if want := []string{"gemini", "aider", "codex", "zz"}; !slices.Equal(got, want) {
		t.Errorf("agent order = %v, want %v", got, want)
	}
	ms := []Machine{{Up: false}, {Up: true}, {Up: true, LoadOK: true, Cores: 8, Load: 1}, {Up: true, LoadOK: true, Cores: 8, Load: 7}}
	slices.SortStableFunc(ms, CompareMachines)
	if !ms[0].LoadOK || ms[0].Load != 1 || ms[3].Up {
		t.Errorf("machine order = %+v; want the freest known machine first and the one that is down last", ms)
	}
}

// TestTaskRefusedNamesTheCardParams: only a refusal of task, task_session
// or human_nonce restarts without the card.
func TestTaskRefusedNamesTheCardParams(t *testing.T) {
	refused := &session.VerbCallError{Hint: &session.VerbHint{Param: "task"}}
	other := &session.VerbCallError{Hint: &session.VerbHint{Param: "agent"}}
	if !TaskRefused(refused) || TaskRefused(other) || TaskRefused(&session.VerbCallError{}) || TaskRefused(nil) {
		t.Fatal("TaskRefused misread a refusal")
	}
}

// TestBranchesReadsJJBookmarks: in a jj repository the base list is the jj
// bookmarks, as the TUI's sheet read them; guios and guios2 read only git
// branches before the dialogs shared this. The repository is not colocated,
// so git sees no branch and only the jj path can list the bookmark (a
// colocated one exports bookmarks as git branches and cannot tell the two
// paths apart).
//
// Negative control: without the jj case, a jj repository lists no base.
func TestBranchesReadsJJBookmarks(t *testing.T) {
	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj is not on PATH")
	}
	root := t.TempDir()
	t.Setenv("JJ_CONFIG", filepath.Join(root, "jjconfig.toml"))
	if err := os.WriteFile(filepath.Join(root, "jjconfig.toml"), []byte("[user]\nname = \"t\"\nemail = \"t@example.invalid\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "repo")
	for _, args := range [][]string{{"git", "init", "--no-colocate", repo}, {"bookmark", "create", "feature-x", "-r", "@"}} {
		cmd := exec.Command("jj", args...)
		cmd.Dir = root
		if args[0] != "git" {
			cmd.Dir = repo
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("jj %v: %v\n%s", args, err, out)
		}
	}
	if got := Branches(repo); !slices.Contains(got, "feature-x") {
		t.Fatalf("Branches = %v, want the jj bookmark feature-x", got)
	}
}
