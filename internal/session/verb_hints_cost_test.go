package session

import (
	"strings"
	"testing"
)

// TestClosestMatch_LongTargetIsCheap checks that the did-you-mean hint costs
// the same for a huge verb name as for a plausible one.
//
// The request line limit is 16 MiB and anything that can open the daemon socket
// can send one. closestMatch used to run a full Levenshtein comparison against
// every registered verb, so a 16 MiB name burned about five seconds of CPU on
// the connection's own goroutine, every request, for a suggestion that was
// always empty. The distance is at least the length difference, so a candidate
// that far away can never win and must never be compared: the count of
// comparisons, not a clock, is what this checks.
func TestClosestMatch_LongTargetIsCheap(t *testing.T) {
	known := knownVerbNames()
	if len(known) == 0 {
		t.Fatal("no verbs registered")
	}

	before := closestMatchCompared.Load()
	if got := closestMatch("list-verb", known); got != "list-verbs" {
		t.Fatalf("closestMatch(list-verb) = %q, want list-verbs", got)
	}
	if closestMatchCompared.Load() == before {
		t.Fatal("a near miss compared no candidate, so the counter does not see the work")
	}

	for _, size := range []int{1 << 16, 1 << 20, 4 << 20, 16 << 20} {
		target := strings.Repeat("a", size)
		before := closestMatchCompared.Load()
		if got := closestMatch(target, known); got != "" {
			t.Errorf("closestMatch on a %d-byte verb suggested %q", size, got)
		}
		if n := closestMatchCompared.Load() - before; n != 0 {
			t.Errorf("closestMatch on a %d-byte verb computed %d edit distances, want none", size, n)
		}
	}
}

// TestEchoName_BoundsTheResponse checks that a caller-supplied name echoed into
// an error message cannot make the response scale with the request.
func TestEchoName_BoundsTheResponse(t *testing.T) {
	if got := echoName("list-verbs"); got != "list-verbs" {
		t.Errorf("echoName truncated a short name: %q", got)
	}

	huge := strings.Repeat("a", 16<<20)
	got := echoName(huge)
	if len(got) > maxEchoedName+64 {
		t.Errorf("echoName returned %d bytes for a %d-byte name", len(got), len(huge))
	}
	if !strings.HasPrefix(got, "aaaa") {
		t.Errorf("echoName dropped the prefix the caller sent: %q", got)
	}
	if !strings.Contains(got, "16777216 bytes") {
		t.Errorf("echoName did not report the real length: %q", got)
	}
}
