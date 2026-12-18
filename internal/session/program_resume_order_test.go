package session

import (
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"tuios.dev/progresume"
)

// TestResumeReportOrderSurvivesManyOwners holds OSC 7577's ordering rule: a
// terminal MUST ignore a report whose time is earlier than that of the last
// report it accepted for the same pid. The times were kept in a map that was
// dropped whole once 32 owners had reported, so after that an earlier report
// of an owner, still inside the time window, replaced its later record.
//
// The pane's shell is this test process, so it owns its own reports, and a
// child it starts is a second owner below it.
func TestResumeReportOrderSurvivesManyOwners(t *testing.T) {
	tok, err := progresume.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Skipf("no child process to report for: %v", err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })

	r := newPaneResume(tok)
	p := &PTY{proc: self}
	now := time.Now()
	report := func(pid int, at time.Time, argv ...string) []byte {
		seq := progresume.Sequence(progresume.Message{PID: pid, Time: at.Unix(), Argv: argv}, tok)
		return []byte(seq[2 : len(seq)-2])
	}

	r.last = map[int]int64{}
	for pid := 1_000_000; len(r.last) < 31; pid++ {
		r.last[pid] = now.Unix()
	}
	r.note(p, report(os.Getpid(), now, "/bin/later"), now)
	if r.rec == nil || !slices.Equal(r.rec.argv, []string{"/bin/later"}) {
		t.Fatalf("ASSERTION: the owner's report was not accepted (record %+v), so the order rule is not exercised", r.rec)
	}
	r.note(p, report(child.Process.Pid, now, "/bin/child"), now)
	if _, kept := r.last[child.Process.Pid]; !kept {
		t.Fatal("ASSERTION: the child's report was not accepted, so it filled no slot")
	}

	r.note(p, report(os.Getpid(), now.Add(-5*time.Second), "/bin/earlier"), now)
	if r.rec == nil || !slices.Equal(r.rec.argv, []string{"/bin/later"}) {
		t.Fatalf("an earlier report of the owner replaced its later record: %+v", r.rec)
	}
}
