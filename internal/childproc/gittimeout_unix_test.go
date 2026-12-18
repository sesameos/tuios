//go:build unix

package childproc

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestGitTimeoutHoldsWithAHungChild is a regression test for the review of
// #956: a git whose child keeps the output open, as git-remote-https does on
// a remote that stopped answering, must not hold a git past its context. It
// runs through Git, which every git tuios starts goes through, so the guard
// holds for every caller. The fake git answers the config read Git makes
// first, so the hang is in the command itself. The fake and its child sleep
// for a day, so only the context and gitWaitDelay can end Run. The guard is
// far past both; a Run the guard ended waited on the child.
func TestGitTimeoutHoldsWithAHungChild(t *testing.T) {
	bin := t.TempDir()
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("needs sleep")
	}
	pidFile := filepath.Join(t.TempDir(), "child")
	fake := "#!/bin/sh\n[ \"$1\" = config ] && exit 0\n" + sleep + " 86400 &\necho $! >" + pidFile + "\n" + sleep + " 86400\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	cmd := Git(ctx, t.TempDir(), "fetch")
	var out strings.Builder
	cmd.Stdout = &out
	done := make(chan error, 1)
	go func() { done <- cmd.Run() }()
	select {
	case err = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("Git was still running at the test's guard: it waited on the child")
	}
	if took := time.Since(start); err == nil || took < 500*time.Millisecond {
		t.Fatalf("Git returned after %v with %v, want an error once the timeout passed", took, err)
	}
	if runtime.GOOS == "linux" {
		b, _ := os.ReadFile(pidFile)
		pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		time.Sleep(100 * time.Millisecond)
		if pid > 0 && syscall.Kill(pid, 0) == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Errorf("git's child %d still runs after Git returned", pid)
		}
	}
}
