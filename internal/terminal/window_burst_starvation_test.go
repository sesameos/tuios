package terminal

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/config"
)

func burstPayload() []byte {
	var b []byte
	for i := range 64 {
		b = append(b, fmt.Sprintf("/usr/share/doc/package-%04d/README.md %d\r\n", i, i*7919)...)
	}
	return b
}

func startBurst(w *Window) (stop func(), offered *atomic.Int64) {
	done := make(chan struct{})
	var count atomic.Int64
	var wg sync.WaitGroup
	payload := burstPayload()
	wg.Go(func() {
		for {
			select {
			case <-done:
				return
			default:
				w.WriteOutputAsync(payload)
				count.Add(1)
			}
		}
	})
	return func() {
		close(done)
		wg.Wait()
	}, &count
}

func newBurstTestWindow(t *testing.T, id string) *Window {
	t.Helper()
	ptyDataChan := make(chan struct{}, 1)
	drainDone := make(chan struct{})
	go func() {
		for {
			select {
			case <-ptyDataChan:
			case <-drainDone:
				return
			}
		}
	}()
	t.Cleanup(func() { close(drainDone) })

	w := NewDaemonWindow(id, "burst", 0, 0, 80, 24, 0, "pty-"+id, ptyDataChan, config.DefaultScrollbackLines)
	t.Cleanup(w.Close)
	return w
}

// TestBackgroundBurstDoesNotStarveCompositor is the regression test for the
// echo collapse: with a sustained burst in a background pane, keystrokes in the
// focused pane took tens of seconds to appear and the backlog grew without
// bound.
//
// The input path was never the problem. The compositor was. It must take the
// read side of every window's ioMu on every frame, and outputWriter held the
// exclusive side across the whole pending batch. Parsing a 256KiB batch of
// line-heavy output costs tens of milliseconds, sync.RWMutex parks readers
// behind a queued writer, and a bursting pane always has more data waiting, so
// the writer re-queued immediately and the renderer never got in. Frames
// stopped for every pane at once, which is why an echo in an unrelated pane
// never arrived even though the keystroke reached its PTY promptly.
//
// So this checks the property that bounds the compositor's wait: no hold of
// the exclusive side feeds the emulator more than maxVTChunk bytes. A reader
// that queued during one hold gets in before the next writer, so it waits for
// at most one chunk's parse. The largest hold is counted, not timed, so the
// result does not depend on the machine's load; the compositor's reads during
// the burst must still all get in.
func TestBackgroundBurstDoesNotStarveCompositor(t *testing.T) {
	w := newBurstTestWindow(t, "burst-window-0001")
	largestLockedFeed.Store(0)

	stop, offered := startBurst(w)
	for range 120 {
		w.RLockIO()
		if w.Terminal != nil {
			_ = w.Terminal.CursorPosition()
		}
		w.RUnlockIO()
		time.Sleep(time.Millisecond)
	}
	stop()

	if offered.Load() == 0 {
		t.Fatal("burst produced no output, so this pass proves nothing")
	}
	largest := largestLockedFeed.Load()
	if largest == 0 {
		t.Fatal("no output reached the emulator, so this pass proves nothing")
	}
	if largest > maxVTChunk {
		t.Errorf("one hold of the window's exclusive lock fed the emulator %d bytes, more than the %d chunk "+
			"a compositor read may wait behind: a bursting pane starves the renderer", largest, maxVTChunk)
	}
}

// TestBackgroundBurstDoesNotDropInput is the other half of the requirement.
// Shedding a bursting pane's intermediate frames is correct, because nobody can
// read them. Shedding a keystroke never is. This sends input throughout a
// sustained burst and requires every byte to arrive, in order.
func TestBackgroundBurstDoesNotDropInput(t *testing.T) {
	burstWin := newBurstTestWindow(t, "burst-window-0002")

	var mu sync.Mutex
	var received []byte
	inputWin := newBurstTestWindow(t, "input-window-0003")
	inputWin.DaemonWriteFunc = func(b []byte) error {
		mu.Lock()
		defer mu.Unlock()
		received = append(received, b...)
		return nil
	}

	stop, offered := startBurst(burstWin)
	defer stop()
	time.Sleep(200 * time.Millisecond)

	const keystrokes = 60
	var sent []byte
	for i := range keystrokes {
		key := []byte{byte('a' + i%26)}
		if err := inputWin.SendInput(key); err != nil {
			t.Fatalf("keystroke %d rejected: %v", i, err)
		}
		sent = append(sent, key...)
		time.Sleep(5 * time.Millisecond)
	}

	if offered.Load() == 0 {
		t.Fatal("burst produced no output, so this pass proves nothing")
	}

	mu.Lock()
	got := string(received)
	mu.Unlock()
	if got != string(sent) {
		t.Errorf("input lost or reordered under burst:\n got %q\nwant %q", got, sent)
	}
}
