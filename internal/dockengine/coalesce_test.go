//go:build unix

package dockengine

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/config"
)

type gatedRun struct {
	in, out string
}

func newGatedRun(t *testing.T) gatedRun {
	t.Helper()
	dir := t.TempDir()
	g := gatedRun{in: filepath.Join(dir, "in"), out: filepath.Join(dir, "out")}
	for _, p := range []string{g.in, g.out} {
		if err := syscall.Mkfifo(p, 0o600); err != nil {
			t.Fatalf("mkfifo: %v", err)
		}
	}
	return g
}

func (g gatedRun) command(then string) string {
	return "read _ <" + g.in + "; read _ <" + g.out + "; " + then
}

func (g gatedRun) pass(t *testing.T, fifo string) {
	t.Helper()
	f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open %s: %v", fifo, err)
	}
	if _, err := f.WriteString("\n"); err != nil {
		t.Fatalf("write %s: %v", fifo, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", fifo, err)
	}
}

func pendingOf(e *Engine, c *Component) (running, pending bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return c.running, c.pending
}

// TestDockEngineCoalescesAnEventMidRun: an event that lands while the command
// is running is kept as one pending re-run rather than dropped, for a rail
// section and a dock cell alike. Their value is about the state now, and an
// event that lands mid-run would otherwise leave the old value on screen until
// the next event (issue 1416).
//
// The command stops at two FIFOs, in and out. The test passes a gate by
// opening its FIFO for writing, which returns only once the command has opened
// it for reading, so each pass is a handoff that says where the run is. The
// run is held between its two gates while the events fire, so they land in
// flight by construction. The second run is held the same way and holds
// no pending re-run of its own, and nothing fires after it, so a third run
// cannot start.
//
// Negative control, confirmed red: drop the Coalesce branch from fire. The
// pending re-run is never recorded.
func TestDockEngineCoalescesAnEventMidRun(t *testing.T) {
	t.Run("rail section", func(t *testing.T) {
		testDockEngineCoalesces(t, &Component{Name: "rail/custom", MultiLine: true, Coalesce: true})
	})
	t.Run("dock cell", func(t *testing.T) {
		testDockEngineCoalesces(t, &Component{Name: "custom/slow"})
	})
}

func testDockEngineCoalesces(t *testing.T, comp *Component) {
	mark := filepath.Join(t.TempDir(), "mark")
	if err := os.WriteFile(mark, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g := newGatedRun(t)
	comp.Command = g.command("cat " + mark)
	comp.Refresh = config.DockRefresh{Kind: config.DockRefreshEvent, Events: []string{"window-focused"}}
	engine := New([]*Component{comp}, nil)
	t.Cleanup(engine.Stop)
	comp = engine.comps[comp.Name]
	engine.SetRailContext(RailContext{Width: 26, Height: 10})
	engine.Start()

	g.pass(t, g.in)
	engine.fire(comp)
	engine.fire(comp)
	if running, pending := pendingOf(engine, comp); !running || !pending {
		t.Fatalf("two events mid-run left running=%v pending=%v, want one pending re-run", running, pending)
	}
	g.pass(t, g.out)
	if first := awaitDockUpdate(t, engine); first.Text != "first" {
		t.Fatalf("the first run read %q, want first", first.Text)
	}

	if err := os.WriteFile(mark, []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.pass(t, g.in)
	if running, pending := pendingOf(engine, comp); !running || pending {
		t.Fatalf("the re-run has running=%v pending=%v, want it running with no re-run of its own: two events cost two re-runs", running, pending)
	}
	g.pass(t, g.out)
	if second := awaitDockUpdate(t, engine); second.Text != "second" {
		t.Fatalf("the pending re-run read %q, want second", second.Text)
	}
}

// TestDockEngineDropsAnIntervalMidRun is the other half of the rule. A cell
// slower than its interval polls at the rate it can manage, so the interval
// that lands mid-run is dropped and queues nothing, and the process count stays
// at one. The deadline is an hour off, so the only trigger here is the fire this
// test makes while the run is held between its gates.
//
// Negative control: make fire keep a re-run for every kind of refresh. The
// run records a pending re-run.
func TestDockEngineDropsAnIntervalMidRun(t *testing.T) {
	g := newGatedRun(t)
	comp := &Component{
		Name:    "custom/poll",
		Command: g.command("echo polled"),
		Refresh: config.DockRefresh{Kind: config.DockRefreshInterval, Interval: time.Hour},
	}
	engine := New([]*Component{comp}, nil)
	t.Cleanup(engine.Stop)
	comp = engine.comps[comp.Name]
	engine.Start()

	g.pass(t, g.in)
	engine.fire(comp)
	if running, pending := pendingOf(engine, comp); !running || pending {
		t.Fatalf("an interval mid-run left running=%v pending=%v, want it dropped", running, pending)
	}
	g.pass(t, g.out)
	if u := awaitDockUpdate(t, engine); u.Text != "polled" {
		t.Fatalf("the run read %q, want polled", u.Text)
	}
}
