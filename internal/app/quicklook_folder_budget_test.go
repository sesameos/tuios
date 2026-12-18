package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/Gaurav-Gosain/tuios/internal/chromekit"
	"github.com/Gaurav-Gosain/tuios/internal/config"
	"github.com/Gaurav-Gosain/tuios/internal/overlay"
)

// TestQuickLookFolderFrameBudget holds a folder in quick look to its budget.
// A listing holds up to 2000 rows (fileViewMaxEntries), read from a folder of
// any size. A frame where nothing changed makes no allocation, a move of the
// selection draws only the rows on screen, so a move in the full folder
// costs about what a move in a small one does. The selection must reach the
// panel: a move that left the frame as it was would be a walk the person
// cannot see.
//
// A move and its frame are counted in allocations, which no machine load
// changes: each drawn row builds its row, so a frame that draws only the rows
// on screen allocates the same in the full folder as in a small one, and a
// frame that walks every row allocates for each of the 2000. Allocation counts
// change under -race, so that part skips there.
func TestQuickLookFolderFrameBudget(t *testing.T) {
	ascii, nerd, panels := chromekit.UseASCII(), overlay.UseNerdFonts(), chromekit.FramePanels()
	shipped := config.Global
	t.Cleanup(func() {
		syncOverlaySettings(&shipped)
		chromekit.SetASCII(ascii)
		overlay.SetNerdFonts(nerd)
		chromekit.SetFramePanels(panels)
	})
	open := func(n int) (*OS, []fileEntry) {
		m := keystrokeOS(t, 1, 200, 60)
		m.KeybindRegistry = config.NewKeybindRegistry(config.DefaultConfig())
		syncOverlaySettings(&m.Settings)
		entries := make([]fileEntry, n)
		for i := range entries {
			name := fmt.Sprintf("file%05d.go", i)
			entries[i] = fileEntry{Name: name, Icon: fileIconFor(name, false)}
		}
		target := quickLookTarget{path: "/src", name: "src", dir: true}
		res := &quickLookResult{target: target, kind: "dir", folder: fileListing{Entries: entries}}
		m.quickLook = quickLookState{open: true, target: target, res: res, inside: true}
		return m, entries
	}
	render := func(m *OS) string {
		content, _, _ := m.renderQuickLook()
		return content
	}

	m, entries := open(fileViewMaxEntries)
	before := render(m)
	if n := testing.AllocsPerRun(10, func() { _ = render(m) }); n > 0 {
		t.Errorf("a folder frame with nothing changed made %.0f allocations, want 0", n)
	}
	m.QuickLookLine(true)
	after := render(m)
	if after == before {
		t.Errorf("a move of the selection left the panel as it was")
	}
	if !strings.Contains(ansi.Strip(after), "file00001.go") {
		t.Errorf("the panel does not show the selected row file00001.go")
	}

	const small = 200
	t.Run("a move costs the same in the full folder", func(t *testing.T) {
		skipAllocCountsUnderRace(t)
		move := func(m *OS) float64 {
			down := true
			return testing.AllocsPerRun(50, func() {
				if m.quickLook.dirSel == len(m.quickLook.res.folder.Entries)-1 || m.quickLook.dirSel == 0 && !down {
					down = !down
				}
				m.QuickLookLine(down)
				_ = render(m)
			})
		}
		sm, _ := open(small)
		full, _ := open(fileViewMaxEntries)
		base, per := move(sm), move(full)
		t.Logf("one move and one frame: %.0f allocations in a folder of %d rows, %.0f in one of %d", per, fileViewMaxEntries, base, small)
		if per > base+8 {
			t.Errorf("one move and one frame made %.0f allocations in a folder of %d rows and %.0f in one of %d, want no more than 8 over the small folder",
				per, fileViewMaxEntries, base, small)
		}
	})

	for m.quickLook.dirSel < len(entries)-1 {
		m.QuickLookLine(true)
	}
	if !strings.Contains(ansi.Strip(render(m)), entries[len(entries)-1].Name) {
		t.Errorf("the panel does not show the last row after the walk")
	}
}
