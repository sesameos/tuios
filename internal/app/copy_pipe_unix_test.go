//go:build unix

package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestRunCopyPipeTimeoutKillsTheGroup: a copy command that times out takes the
// processes it started with it. The command's child sleeps for a day holding
// the write end of a FIFO the test reads, and the read ends only when every
// writer is gone, so it returns exactly when the child dies. A child the
// timeout left running fails at the test's guard.
func TestRunCopyPipeTimeoutKillsTheGroup(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "child")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := runCopyPipe([]string{"sh", "-c", "sh -c 'exec sleep 86400' 3>" + fifo + " & wait"}, "", "x", 200*time.Millisecond)
		done <- err
	}()
	child, err := os.Open(fifo)
	if err != nil {
		t.Fatalf("open %s: %v", fifo, err)
	}
	defer func() { _ = child.Close() }()
	if err := <-done; !errors.Is(err, errCopyPipeTimeout) {
		t.Fatalf("err = %v, want the timeout", err)
	}
	read := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(child)
		read <- err
	}()
	select {
	case err := <-read:
		if err != nil {
			t.Fatalf("read the child's FIFO: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the copy command's child still held its FIFO at the test's guard: the timeout left it running")
	}
}
