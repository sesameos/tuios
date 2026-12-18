package app

import (
	"cmp"
	"math/bits"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/session"
)

// TestBoardSortsALongColumnByItsKeys holds the sort of a task board column to
// a budget, and the order it must keep. A session holds up to 1000 cards, the
// board lists every session's, and Done only grows, so a column can hold
// thousands of rows, and the rows are built again on every task event, every
// change of the agents or the Inbox and every minute.
//
// The budget counts comparisons, which no machine load changes: the sort
// boardStageItems uses (sortBoardPicks with compareBoardPicks) is run on 500
// and 2000 picks from the same fixture, stage times shuffled with a fixed
// seed, and may make at most 2·n·log₂n comparisons. A sort by keys stays
// under it; a sort by insertion makes about n²/4, a million at 2000 picks,
// fifty times over. A timed ratio of the two columns failed on loaded
// runners and a fixed 10 ms ceiling at 12.4 ms on a shared one.
//
// The order is worked out here by its own rule: a blocked card first, then a
// card whose holder needs the person, then the rest; within each, the oldest
// stage time first; on equal stage times, the order the cards were given.
//
// The allocations do not grow with the rows: a row is built once, in its
// place, and its key once per change of the cards, so a column of 1000 rows
// allocates as often as one of 25.
//
// How this test could pass wrongly, and what stops it:
//   - A fixture already in order: the cards are given out of id order, their
//     stage times shuffled, with four cards to a stage time, all three ranks,
//     and a card of the last rank older than a blocked card and than one
//     whose holder needs the person. The fixture is checked for each.
//   - Rows compared by position: a row is named by its card's session and id.
//   - A budget so loose the base meets it: insertion makes about n²/4
//     comparisons, fifty times the limit at 2000 picks.
//   - A sort that skips work by leaving picks unsorted: the counted sort's
//     result is checked to be in order, and the order subtest checks the
//     rows boardStageItems returns.
func TestBoardSortsALongColumnByItsKeys(t *testing.T) {
	t.Run("comparisons", func(t *testing.T) {
		for _, per := range []int{250, 1000} {
			cards := append(boardSortCards("s", per, 91), boardSortCards("s2", per, 92)...)
			picks := make([]boardPick, len(cards))
			for i, c := range cards {
				picks[i] = boardPick{rank: boardSortRank(c), at: c.StageAt, card: i, agent: -1}
			}
			n := len(picks)
			compares := 0
			sortBoardPicks(picks, func(a, b boardPick) int {
				compares++
				return compareBoardPicks(a, b)
			})
			if !slices.IsSortedFunc(picks, compareBoardPicks) {
				t.Fatalf("sortBoardPicks left %d picks out of order", n)
			}
			limit := 2 * n * bits.Len(uint(n))
			t.Logf("sorting %d picks made %d comparisons (limit %d)", n, compares, limit)
			if compares > limit {
				t.Errorf("sorting %d picks made %d comparisons, want at most 2·n·log₂n = %d", n, compares, limit)
			}
		}
	})

	t.Run("order", func(t *testing.T) {
		for _, n := range []int{24, 25, 1000} {
			t.Run(strconv.Itoa(n)+" rows", func(t *testing.T) {
				cards := boardSortCards("s", n, 7)
				boardSortFixtureHolds(t, cards)
				m, done := boardSortOS(t, cards)
				rows := m.boardStageItems(m.cockpitList())[done]
				got := make([]string, 0, len(rows))
				for _, r := range rows {
					c := m.Inbox.ck.cards[r.card]
					got = append(got, c.Session+"/"+c.ID)
				}
				if want := boardSortWant(cards); !slices.Equal(got, want) {
					t.Errorf("a Done column of %d cards is in the order\n%v\nwant\n%v", n, got, want)
				}
			})
		}
	})

	t.Run("allocations do not grow with the rows", func(t *testing.T) {
		skipAllocCountsUnderRace(t)
		allocs := func(cards []session.TaskRow) float64 {
			m, done := boardSortOS(t, cards)
			list := m.cockpitList()
			if rows := m.boardStageItems(list)[done]; len(rows) != len(cards) {
				t.Fatalf("the Done column holds %d rows, want the %d cards given", len(rows), len(cards))
			}
			return testing.AllocsPerRun(20, func() { _ = m.boardStageItems(list) })
		}
		at25, at1000 := allocs(boardSortCards("s", 25, 7)), allocs(boardSortCards("s", 1000, 7))
		t.Logf("boardStageItems allocates %v times at 25 rows and %v at 1000", at25, at1000)
		if at1000 > at25 {
			t.Errorf("a Done column of 1000 rows allocates %v times and one of 25 rows %v: want no more at 1000", at1000, at25)
		}
	})
}

func boardSortOS(t *testing.T, cards []session.TaskRow) (*OS, int) {
	t.Helper()
	m := benchAgents200OS(t)
	m.applyInboxSnapshot(InboxSnapshotMsg{Items: benchInboxItems(), Cards: cards})
	done := slices.Index(session.TaskStages, session.TaskStageDone)
	if done < 0 {
		t.Fatal("no Done stage")
	}
	return m, done
}

func boardSortCards(sess string, n int, seed uint64) []session.TaskRow {
	r := rand.New(rand.NewPCG(seed, uint64(n)))
	ids, ages := r.Perm(n), r.Perm(n)
	anchor := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).UnixNano()
	cards := make([]session.TaskRow, 0, n)
	for i := range n {
		c := session.TaskRow{
			ID: "t" + strconv.Itoa(ids[i]+1), Session: sess, Title: "make the retry jitter configurable " + strconv.Itoa(i),
			Stage: session.TaskStageDone, StageAt: anchor - int64(ages[i]/4)*int64(time.Second),
		}
		holder := func(state string) *session.TaskHolder {
			return &session.TaskHolder{Window: "gone" + strconv.Itoa(i), Name: "task" + strconv.Itoa(i), Harness: "codex", State: state, HeldAt: anchor}
		}
		switch i % 5 {
		case 0:
			c.Blocked = &session.TaskBlock{Reason: "waits on the api review", At: anchor}
			if i%10 == 0 {
				c.Holder = holder("needs_input")
			}
		case 1:
			c.Holder = holder("needs_input")
		case 2:
			c.Holder = holder("working")
		}
		cards = append(cards, c)
	}
	return cards
}

func boardSortRank(c session.TaskRow) int {
	switch {
	case c.Blocked != nil:
		return 0
	case c.Holder != nil && c.Holder.State == "needs_input":
		return 1
	}
	return 2
}

func boardSortWant(cards []session.TaskRow) []string {
	want := make([]string, 0, len(cards))
	for rank := range 3 {
		var at []int
		for i, c := range cards {
			if boardSortRank(c) == rank {
				at = append(at, i)
			}
		}
		slices.SortFunc(at, func(a, b int) int {
			return cmp.Or(cmp.Compare(cards[a].StageAt, cards[b].StageAt), cmp.Compare(a, b))
		})
		for _, i := range at {
			want = append(want, cards[i].Session+"/"+cards[i].ID)
		}
	}
	return want
}

func boardSortFixtureHolds(t *testing.T, cards []session.TaskRow) {
	t.Helper()
	ranks := map[int]bool{}
	ties, idsInOrder, timesInOrder := false, true, true
	seen := map[[2]int64]bool{}
	oldest := [3]int64{1<<63 - 1, 1<<63 - 1, 1<<63 - 1}
	newest := [3]int64{-1 << 63, -1 << 63, -1 << 63}
	for i, c := range cards {
		rank := boardSortRank(c)
		ranks[rank] = true
		k := [2]int64{int64(rank), c.StageAt}
		ties = ties || seen[k]
		seen[k] = true
		oldest[rank], newest[rank] = min(oldest[rank], c.StageAt), max(newest[rank], c.StageAt)
		if i > 0 {
			prev, _ := strconv.Atoi(cards[i-1].ID[1:])
			cur, _ := strconv.Atoi(c.ID[1:])
			idsInOrder = idsInOrder && prev < cur
			timesInOrder = timesInOrder && cards[i-1].StageAt <= c.StageAt
		}
	}
	switch {
	case len(ranks) != 3:
		t.Fatalf("the fixture holds ranks %v, want all three", ranks)
	case !ties:
		t.Fatal("the fixture holds no two cards of the same rank and stage time")
	case idsInOrder:
		t.Fatal("the fixture's cards are in the order of their ids")
	case timesInOrder:
		t.Fatal("the fixture's stage times are in the cards' order")
	case len(cards) >= 24 && (oldest[2] >= newest[0] || oldest[2] >= newest[1]):
		t.Fatal("no card of the last rank is older than a blocked card and than one that needs the person")
	}
}
