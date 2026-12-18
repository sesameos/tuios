// Package spawn is the new agent dialog of guios2: a task, the coding
// agent to run it, and where, in the folder of the session shown or in new
// git worktrees, one per attempt.
package spawn

import (
	"slices"

	"github.com/Gaurav-Gosain/tuios/internal/agentspawn"
)

// Agent is a coding agent the dialog offers.
type Agent struct {
	// ID names it in the harness registry, Cmd is the program it runs.
	ID, Cmd   string
	Installed bool
}

// Info is what the dialog reads from the disk as it opens: the agents and
// the git state of the folder.
type Info struct {
	Agents                   []Agent
	Repo, Root, Head, Origin string
	Dirty                    int
	Branches                 []string
}

// Read reads the agents of the harness registry and the git state of
// folder. It runs git, so call it off the main thread.
func Read(folder string) Info {
	var info Info
	for _, a := range agentspawn.ReadAgents() {
		info.Agents = append(info.Agents, Agent{ID: a.ID, Cmd: a.Cmd, Installed: a.Installed})
	}
	SortAgents(info.Agents)
	f := agentspawn.ReadFolder(folder)
	info.Repo, info.Root, info.Head, info.Origin, info.Dirty, info.Branches = f.Repo, f.Root, f.Head, f.Origin, f.Dirty, f.Branches
	return info
}

// SortAgents orders the agents as every new agent dialog does
// (agentspawn.CompareAgents): installed first, then the common ones.
func SortAgents(a []Agent) {
	slices.SortStableFunc(a, func(x, y Agent) int {
		return agentspawn.CompareAgents(agentspawn.Rank{ID: x.ID, Cmd: x.Cmd, Installed: x.Installed}, agentspawn.Rank{ID: y.ID, Cmd: y.Cmd, Installed: y.Installed})
	})
}
