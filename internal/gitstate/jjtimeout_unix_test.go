//go:build unix

package gitstate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/testutil"
)

// TestJJTimeoutHoldsWithAHungChild is a regression test for the review of
// #1470: a jj wrapper whose child keeps stdout open must not hold readJJ, and
// with it tuios new, past countTimeout. The fake and its child sleep for a
// day, so only countTimeout and the wait delay can end readJJ. The guard is
// far past both; a read the guard ended waited on the child.
func TestJJTimeoutHoldsWithAHungChild(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("needs sleep")
	}
	repo := testutil.JJRepo(t, false)
	bin := t.TempDir()
	pidFile := filepath.Join(t.TempDir(), "child")
	fake := "#!/bin/sh\n" + sleep + " 86400 &\necho $! >" + pidFile + "\n" + sleep + " 86400\n"
	if err := os.WriteFile(filepath.Join(bin, "jj"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if b, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	t.Setenv("PATH", bin)
	Forget()
	done := make(chan bool, 1)
	go func() {
		_, ok := readJJ(repo, filepath.Join(repo, ".jj", "repo"))
		done <- ok
	}()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("readJJ answered from a jj that never finished")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("readJJ was still waiting at the test's guard: it waited on the child")
	}
}
