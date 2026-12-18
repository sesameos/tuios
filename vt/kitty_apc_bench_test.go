package vt_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"runtime"
	"testing"

	"tuios.dev/vt"
)

func kittyFrame() []byte {
	px := bytes.Repeat([]byte{1, 2, 3, 255}, 513*720)
	enc := base64.StdEncoding.EncodeToString(px)
	var frame bytes.Buffer
	for off := 0; off < len(enc); off += 4096 {
		end := min(off+4096, len(enc))
		more := 0
		if end < len(enc) {
			more = 1
		}
		if off == 0 {
			fmt.Fprintf(&frame, "\x1b_Ga=T,i=7,f=32,s=513,v=720,q=2,m=%d;", more)
		} else {
			fmt.Fprintf(&frame, "\x1b_Gm=%d;", more)
		}
		frame.WriteString(enc[off:end])
		frame.WriteString("\x1b\\")
	}
	return frame.Bytes()
}

// BenchmarkWriteKittyAPC measures how fast the emulator takes one kitty
// graphics frame (see kittyFrame).
func BenchmarkWriteKittyAPC(b *testing.B) {
	data := kittyFrame()
	e := vt.NewEmulator(80, 24)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for b.Loop() {
		_, _ = e.Write(data)
	}
}

// BenchmarkWriteBareAPC is a kitty frame with the graphics prefix taken
// away, so no handler claims it: what it measures is the parser alone.
func BenchmarkWriteBareAPC(b *testing.B) {
	data := bytes.ReplaceAll(kittyFrame(), []byte("\x1b_G"), []byte("\x1b_X"))
	e := vt.NewEmulator(80, 24)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for b.Loop() {
		_, _ = e.Write(data)
	}
}

// BenchmarkCopyKittyFrame is the reference for the APC budget: one copy of
// the bytes of a kitty frame.
func BenchmarkCopyKittyFrame(b *testing.B) {
	data := kittyFrame()
	dst := make([]byte, len(data))
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for b.Loop() {
		copy(dst, data)
	}
}

// TestAPCPayloadCostsAboutACopy is the budget: the parser takes the payload
// of an APC string in bulk, as a copy, not one byte at a time through its
// state machine. The byte-at-a-time path cost about 170 times the copy, and a
// pane that streams kitty frames spent half of the daemon and of the client
// there. The bytes that take the per-byte path are counted, not timed: a few
// a chunk at most, against the 1.4 MB a frame carries. BenchmarkWriteBareAPC
// and BenchmarkCopyKittyFrame measure the time.
func TestAPCPayloadCostsAboutACopy(t *testing.T) {
	data := bytes.ReplaceAll(kittyFrame(), []byte("\x1b_G"), []byte("\x1b_X"))
	chunks := bytes.Count(data, []byte("\x1b_X"))
	e := vt.NewEmulator(80, 24)
	_, _ = e.Write(data)
	perByte := vt.ParserPutBytes(e)
	limit := 8 * chunks
	t.Logf("one kitty frame of %d bytes in %d chunks: %d bytes through the per-byte path (limit %d)", len(data), chunks, perByte, limit)
	if perByte > limit {
		t.Errorf("the parser took %d of %d APC bytes one at a time, want at most %d (a few a chunk)", perByte, len(data), limit)
	}
}

// TestKittyFrameCopiesPayloadOnce is the allocation budget for a kitty frame
// with a passthrough reading it, as the client has: one copy of the sequence
// for the passthrough, which RawPayload shares, and the decoded image, about
// three quarters of the base64. RawPayload used to be a second copy, three
// times the frame in all.
func TestKittyFrameCopiesPayloadOnce(t *testing.T) {
	data := kittyFrame()
	e := vt.NewEmulator(80, 24)
	e.SetKittyPassthroughFunc(func(*vt.KittyCommand, []byte) {})
	_, _ = e.Write(data)
	const frames = 4
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range frames {
		_, _ = e.Write(data)
	}
	runtime.ReadMemStats(&after)
	alloced := (after.TotalAlloc - before.TotalAlloc) / frames
	per := float64(alloced) / float64(len(data))
	t.Logf("one kitty frame of %d bytes allocates %d bytes (%.2fx)", len(data), alloced, per)
	if per > 2.4 {
		t.Errorf("a kitty frame allocates %.2f times its size, want at most 2.4", per)
	}
}
