package terminal

import (
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"tuios.dev/vt"
)

const batchTrimLines = 2048

func batchTrimChunk(first int) []byte {
	b := make([]byte, 0, 16<<10)
	for n := first; n < first+batchTrimLines; n++ {
		b = append(b, numberedLine(n)...)
	}
	return b
}

func floodPanesWithChunks(t *testing.T, windows []*Window, chunks int) (idle time.Time) {
	t.Helper()
	releases := make([]func(), len(windows))
	for i, w := range windows {
		releases[i] = stallWriter(t, w)
		w.WriteOutputAsync(batchTrimChunk(100000))
	}
	time.Sleep(200 * time.Millisecond)
	for _, w := range windows {
		for c := 1; c < chunks; c++ {
			w.WriteOutputAsync(batchTrimChunk(100000 + c*batchTrimLines))
		}
	}
	for _, release := range releases {
		release()
	}
	drainedAt := make([]time.Time, len(windows))
	var drains sync.WaitGroup
	for i, w := range windows {
		drains.Go(func() {
			w.DrainPendingOutput()
			drainedAt[i] = time.Now()
		})
	}
	done := make(chan struct{})
	go func() {
		drains.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("DrainPendingOutput had not returned after 10s")
	}
	return slices.MinFunc(drainedAt, time.Time.Compare)
}

// TestFloodedDaemonPanesGiveBackTheirBatchAfterASecond holds what a pane costs
// once a flood of large chunks is over. Fifteen chunks of 16 KiB leave the
// output queue at its smallest size but grow the writer's batch to most of
// 256 KiB. Right after the drain the batch is still held, since a pane that
// floods in bursts would otherwise grow it again at every burst, and once the
// pane has stayed idle for a second it is given back. A burst after that still
// reaches the screen.
//
// It reads what it means: the batch's capacity, and how long the writer kept
// it idle, both as the writer records them on its queue (noteBatch). No
// reading depends on when the test runs or what else is on the heap, so a
// loaded runner cannot fail it.
//
// Negative controls: a batch let go as soon as the pane is idle fails the check
// of how long it was kept; one never let go fails the wait for the give-back.
func TestFloodedDaemonPanesGiveBackTheirBatchAfterASecond(t *testing.T) {
	const panes = 6
	const chunks = 15
	const kept = (chunks - 1) * 16 << 10

	burst := chunks * batchTrimLines
	depth := 1
	if vt.Backend == "ghostty" {
		depth = 2 * burst
	}
	windows := make([]*Window, panes)
	for i := range windows {
		windows[i] = memoryWindow(t, "batch-"+strconv.Itoa(i), 12, 6, depth)
	}
	floodPanesWithChunks(t, windows, chunks)
	for i, w := range windows {
		w.outputQ.mu.Lock()
		slots := len(w.outputQ.buf)
		w.outputQ.mu.Unlock()
		if slots > outputQueueKeep {
			t.Fatalf("pane %d: the flood grew the queue to %d slots, want it at %d or fewer so only the batch grew",
				i, slots, outputQueueKeep)
		}
		if held, _ := w.outputQ.heldBatch(); held < kept {
			t.Fatalf("pane %d holds a batch of %d bytes right after the drain, want the grown batch (at least %d bytes) "+
				"kept until the pane has been idle for a second", i, held, kept)
		}
	}

	guard := time.Now().Add(30 * time.Second)
	for i, w := range windows {
		var held int
		var idle time.Duration
		for {
			if held, idle = w.outputQ.heldBatch(); held <= outputBatchKeep {
				break
			}
			if time.Now().After(guard) {
				t.Fatalf("pane %d still holds a batch of %d bytes at the test's guard, want at most %d: it was never given back",
					i, held, outputBatchKeep)
			}
			time.Sleep(20 * time.Millisecond)
		}
		if idle < outputQueueTrimAfter {
			t.Fatalf("pane %d let its batch go after %v idle, want it kept for %v", i, idle, outputQueueTrimAfter)
		}
	}
	runtime.KeepAlive(windows)

	w := windows[0]
	w.LockIO()
	w.SetScrollbackMaxLines(burst + 16)
	w.UnlockIO()
	first := 100000 + chunks*batchTrimLines
	for c := range chunks {
		w.WriteOutputAsync(batchTrimChunk(first + c*batchTrimLines))
	}
	drainWithin(t, w, 10*time.Second)
	want := strconv.Itoa(first + chunks*batchTrimLines - 1)
	got := paneLines(w)
	if len(got) == 0 || got[len(got)-1] != want {
		t.Fatalf("after the burst that followed the give-back the pane ends %q, want its last line %q",
			got[max(0, len(got)-7):], want)
	}
	if len(got) < burst {
		t.Fatalf("after the burst that followed the give-back the pane holds %d lines, want all %d of the burst",
			len(got), burst)
	}
	last := first + burst - 1
	for i, line := range got {
		if want := strconv.Itoa(last - (len(got) - 1 - i)); line != want {
			t.Fatalf("line %d of %d held after the burst that followed the give-back is %q, want %q",
				i+1, len(got), line, want)
		}
	}
}
