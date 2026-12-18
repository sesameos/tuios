package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tuios.dev/progresume"
)

// TestHostResumeReportsAgainWhenTheTerminalIsBack holds OSC 7577's guidance
// that a program SHOULD report again when it gets the terminal back, such as
// after it is continued from a stop: in a last-write-wins terminal another
// program's report replaced this one while it was stopped. A client that has
// already reported for its session reports nothing more until the terminal
// comes back, and then reports once again.
func TestHostResumeReportsAgainWhenTheTerminalIsBack(t *testing.T) {
	tok, err := progresume.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	for _, back := range []tea.Msg{tea.ResumeMsg{}, hostTerminalBackMsg{}} {
		m := &OS{Client: ClientLocal, IsDaemonSession: true, SessionName: "work"}
		m.hostResume.token, m.hostResume.bin = tok, "/nix/store/abc-tuios/bin/tuios"
		if m.hostResumeAfter() == nil {
			t.Fatal("ASSERTION: the first update reported nothing, so the test proves nothing")
		}
		if m.hostResumeAfter() != nil {
			t.Fatal("ASSERTION: a second update reported again with the terminal unchanged")
		}
		m.rendererRestarted(back)
		cmd := m.hostResumeAfter()
		if cmd == nil {
			t.Fatalf("after %T the client did not report again", back)
		}
		if raw, ok := cmd().(tea.RawMsg); !ok || !strings.Contains(raw.Msg.(string), "\x1b]7577;") {
			t.Errorf("after %T the report is %#v, want an OSC 7577 sequence", back, cmd())
		}
	}
}
