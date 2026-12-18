package terminal

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/config"
)

// TestCoalescerEmitsQuietPaneImmediately is the property the leading edge
// exists for. A pane that has been silent has nothing to coalesce with, so its
// first output has no reason to wait for anything. The window runs in a
// synctest bubble, so "at once" is exact: no time passes between the write and
// its render signal.
func TestCoalescerEmitsQuietPaneImmediately(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ptyData := make(chan struct{}, 1)
		w := NewDaemonWindow("coal-lead", "pane", 0, 0, 80, 24, 0, "pty-coal-lead", ptyData, config.DefaultScrollbackLines)
		if w == nil {
			t.Fatal("NewDaemonWindow returned nil")
		}
		defer w.Close()

		for i := range 5 {
			time.Sleep(30 * time.Millisecond)
			select {
			case <-ptyData:
			default:
			}

			start := time.Now()
			w.WriteOutputAsync([]byte("x"))
			<-ptyData
			if waited := time.Since(start); waited != 0 {
				t.Fatalf("quiet write %d waited %v for its render signal; the leading edge is gone "+
					"and every echoed keystroke is paying a tick period again", i, waited)
			}
		}
	})
}

// TestCoalescerCapsAFloodingPane is the property the coalescer exists for. A
// pane writing continuously must not raise a render signal per write, or the
// compositor is asked to draw partial frames as fast as the guest can produce
// them. In a synctest bubble the flood's writes and the coalescer's ticks fall
// at exact times, so the count of signals is a count, not a sample.
func TestCoalescerCapsAFloodingPane(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ptyData := make(chan struct{}, 1)
		w := NewDaemonWindow("coal-cap", "pane", 0, 0, 80, 24, 0, "pty-coal-cap", ptyData, config.DefaultScrollbackLines)
		if w == nil {
			t.Fatal("NewDaemonWindow returned nil")
		}
		defer w.Close()

		const (
			flood  = 200 * time.Millisecond
			period = 8 * time.Millisecond
			every  = 200 * time.Microsecond
		)

		signals := 0
		for written := time.Duration(0); written < flood; written += every {
			w.WriteOutputAsync([]byte("flood "))
			time.Sleep(every)
			select {
			case <-ptyData:
				signals++
			default:
			}
		}

		if maxSignals := int(flood/period) + 1; signals > maxSignals {
			t.Errorf("flooding pane raised %d render signals in %v, cap allows %d: "+
				"the rate limit is gone and the compositor is drawing partial frames",
				signals, flood, maxSignals)
		}
		if signals == 0 {
			t.Error("flooding pane raised no render signals at all")
		}
	})
}
