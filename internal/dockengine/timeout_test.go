//go:build unix

package dockengine

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const testDockTimeout = 50 * time.Millisecond

func awaitDockUpdate(t *testing.T, e *Engine) Update {
	t.Helper()
	select {
	case u := <-e.Updates():
		return u
	case <-time.After(30 * time.Second):
		t.Fatal("no update came by the test's guard: the engine never ended the run")
		return Update{}
	}
}

// TestDockComponentTimeoutKillsAForkedChild is issue 141. Each command here
// leaves a child holding the stdout pipe after the shell is killed, so a read
// that waits for EOF waits for the child, and the deadline does nothing. The
// children sleep for a day, so only the engine's timeout, the group kill and
// the wait grace can produce the update.
//
// The escaped case is the child the group kill cannot reach: setsid moves it
// into a session of its own, so the signal misses it and it goes on holding
// the pipe. The wait grace is what ends the read there, and the test kills
// that child itself from its pid file.
func TestDockComponentTimeoutKillsAForkedChild(t *testing.T) {
	cases := []struct{ name, command, needs string }{
		{"trailing_command", "sleep 86400; true", ""},
		{"background_job", "sleep 86400 & wait", ""},
		{"subshell", "(sleep 86400)", ""},
		{"pipeline", "sleep 86400 | cat", ""},
		{"escaped_child", "setsid sleep 86400 & echo $! >%s; wait", "setsid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.needs != "" {
				if _, err := exec.LookPath(tc.needs); err != nil {
					t.Skipf("this machine has no %s", tc.needs)
				}
			}
			command := tc.command
			if strings.Contains(command, "%s") {
				pidFile := filepath.Join(t.TempDir(), "pid")
				command = fmt.Sprintf(command, pidFile)
				t.Cleanup(func() {
					if b, err := os.ReadFile(pidFile); err == nil {
						if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
							_ = syscall.Kill(pid, syscall.SIGKILL)
						}
					}
				})
			}
			engine := New([]*Component{{
				Name: "custom/hang", Command: command, MaxWidth: 24,
			}}, nil)
			engine.timeout = testDockTimeout
			t.Cleanup(engine.Stop)
			engine.Start()

			u := awaitDockUpdate(t, engine)
			if u.Err != fmt.Sprintf("timed out after %s", testDockTimeout) {
				t.Fatalf("a hung component's update is %+v, want the timeout", u)
			}
			engine.ApplyUpdate(u)
			if got := engine.Text("custom/hang"); got != "" {
				t.Fatalf("a hung component drew %q", got)
			}
		})
	}
}

// TestDockComponentTimeoutLeavesNoOrphan is the other half: the deadline has to
// kill the tree, not just unblock the read. A component that times out every
// interval and leaves one process behind each time is a leak that grows.
//
// The orphan sleeps for a day holding the write end of a FIFO the test reads.
// The read ends only when every writer is gone, so it returns exactly when the
// orphan dies; an orphan the deadline did not kill hangs it until the test
// binary's -timeout.
func TestDockComponentTimeoutLeavesNoOrphan(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "orphan")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	command := fmt.Sprintf("sh -c 'exec sleep 86400' 3>%s & wait", fifo)

	engine := New([]*Component{{
		Name: "custom/hang", Command: command, MaxWidth: 24,
	}}, nil)
	engine.timeout = testDockTimeout
	t.Cleanup(engine.Stop)
	engine.Start()

	orphan, err := os.Open(fifo)
	if err != nil {
		t.Fatalf("open %s: %v", fifo, err)
	}
	defer orphan.Close()

	if u := awaitDockUpdate(t, engine); u.Err == "" {
		t.Fatalf("a hung component reported success: %+v", u)
	}
	if b, err := io.ReadAll(orphan); err != nil || len(b) != 0 {
		t.Fatalf("the orphan's FIFO read %q, %v, want a clean end once it died", b, err)
	}
}
