package vt

import (
	"math/bits"
	"testing"
)

// TestResizeCostDoesNotScaleWithMarks is the budget: a guest that leaves
// 1,000 marks in a long line, with 1,000 placements to remap, must not make
// a resize step walk the line for each of them. Finding each mark by a walk
// of its line made a step 50 times dearer, so a guest could stall a drag.
//
// The work is counted, not timed: each mark and each remapped placement is
// found by a binary search of its line's rows, so a step makes at most about
// log₂(rows)+1 probes for each, and a walk makes about rows/2.
// BenchmarkResizeMarks1000 and BenchmarkResizeMarks0 measure the time.
func TestResizeCostDoesNotScaleWithMarks(t *testing.T) {
	const marks, placements = 1000, 1000
	tm := marksTerminal(t, marks)
	defer func() { _ = tm.Close() }()
	var remap func(int) int
	tm.SetReflowFunc(func(r func(int) int) { remap = r })

	before := reflowLocateProbes.Load()
	tm.Resize(199, 50)
	if remap == nil {
		t.Fatal("the resize did not reflow")
	}
	for p := range placements {
		_ = remap(p)
	}
	probes := reflowLocateProbes.Load() - before

	const lineRows = 50000/199 + 1
	limit := uint64((marks + placements + 8) * (bits.Len(lineRows) + 1))
	t.Logf("a resize step with %d marks and %d placements made %d probes (limit %d)", marks, placements, probes, limit)
	if probes == 0 {
		t.Fatal("the resize found no mark by locate, so the budget measures nothing")
	}
	if probes > limit {
		t.Errorf("a resize step with %d marks and %d placements made %d probes, want at most %d (a binary search each)",
			marks, placements, probes, limit)
	}
}
