package testutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adrg/xdg"
)

var subprocessHarness = map[string]bool{
	"e2e": true,
}

var libraryInWaiting = map[string]bool{
	"internal/composer": true,
}

// TestEveryTestPackageIsolatesTheXDGTree is the cheap half of the guard, and
// the one that names the package at fault.
//
// A package whose TestMain does not isolate runs against the developer's own
// config and state: it writes into them, and it reads them, so it asserts
// against whatever that machine happens to hold. Neither shows up as a failure
// in the package doing it, which is why the requirement is checked from
// outside. Adding the first test to a new package now fails this until that
// package opts in, and that is the property a helper each test has to remember
// to call cannot have.
func TestEveryTestPackageIsolatesTheXDGTree(t *testing.T) {
	root := moduleRootFrom(t)

	var missing []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		switch name := d.Name(); {
		case path == root:
			return nil
		case name == "testdata" || strings.HasPrefix(name, "."):
			return filepath.SkipDir
		}
		if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(root, path)
		if !subprocessHarness[rel] && !libraryInWaiting[rel] && !isolatedOrTestFree(t, path) {
			missing = append(missing, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	for _, pkg := range missing {
		t.Errorf("%s has tests but no TestMain calling testutil.RunIsolated, so it runs against the developer's own XDG directories", pkg)
	}
}

func isolatedOrTestFree(t *testing.T, dir string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var tests []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), "_test.go") {
			tests = append(tests, filepath.Join(dir, e.Name()))
		}
	}
	if len(tests) == 0 {
		return true
	}
	for _, path := range tests {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if strings.Contains(string(src), "testutil.RunIsolated(") {
			return true
		}
	}
	return false
}

// TestIsolationReportsWhatTheRunTouched pins the reporting the guard depends
// on. A checker that returns clean whatever happened leaves exactly the hole it
// was written to close.
func TestIsolationReportsWhatTheRunTouched(t *testing.T) {
	dir := t.TempDir()
	kept := filepath.Join(dir, "kept")
	edited := filepath.Join(dir, "edited")
	for _, p := range []string{kept, edited} {
		if err := os.WriteFile(p, []byte("before"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	before, err := hashDirs([]string{dir})
	if err != nil {
		t.Fatalf("hashDirs: %v", err)
	}
	if err := os.WriteFile(edited, []byte("after"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "created"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(kept); err != nil {
		t.Fatal(err)
	}

	after, err := hashDirs([]string{dir})
	if err != nil {
		t.Fatalf("hashDirs: %v", err)
	}
	report := diffDirs(before, after)
	if report == nil {
		t.Fatal("a run that created, changed and removed a file was reported as clean")
	}
	for _, want := range []string{
		"created " + filepath.Join(dir, "created"),
		"modified " + edited,
		"removed " + kept,
	} {
		if !strings.Contains(report.Error(), want) {
			t.Errorf("report does not mention %q:\n%v", want, report)
		}
	}
}

// TestIsolationPassesAnUntouchedTree keeps the guard from failing every run for
// reasons of its own. A directory that does not exist is the ordinary case on a
// machine that has never run tuios, and it must read as clean.
func TestIsolationPassesAnUntouchedTree(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	absent := filepath.Join(dir, "never-created")

	before, err := hashDirs([]string{dir, absent})
	if err != nil {
		t.Fatalf("hashDirs: %v", err)
	}
	after, err := hashDirs([]string{dir, absent})
	if err != nil {
		t.Fatalf("hashDirs: %v", err)
	}
	if report := diffDirs(before, after); report != nil {
		t.Fatalf("an untouched tree was reported as dirty:\n%v", report)
	}
}

// TestRedirectCheckCatchesAnEscapedGlobal covers stillRedirected, which is what
// each test binary checks for itself after its own run.
func TestRedirectCheckCatchesAnEscapedGlobal(t *testing.T) {
	tmp := t.TempDir()
	if err := stillRedirected(tmp); err == nil {
		t.Fatal("globals pointing at the real home were reported as redirected")
	}
	if err := stillRedirected(os.Getenv("XDG_STATE_HOME")); err != nil {
		t.Fatalf("this binary's own tree was reported as escaped: %v", err)
	}
}

// TestSearchDirsStayInsideTheTree checks that the system search lists, which
// xdg.SearchConfigFile and xdg.SearchDataFile walk after the user's own
// directory, point into the throwaway tree. A machine that layers config
// through XDG_CONFIG_DIRS, such as a Nix-built wrapper with a read-only
// config.toml, otherwise hands that file to every test that loads config.
func TestSearchDirsStayInsideTheTree(t *testing.T) {
	tree := filepath.Clean(os.Getenv("HOME")) + string(filepath.Separator)
	for name, dirs := range map[string][]string{"XDG_CONFIG_DIRS": xdg.ConfigDirs, "XDG_DATA_DIRS": xdg.DataDirs} {
		for _, dir := range dirs {
			if !strings.HasPrefix(filepath.Clean(dir)+string(filepath.Separator), tree) {
				t.Errorf("%s holds %s, outside the throwaway tree %s", name, dir, tree)
			}
		}
	}
}

// TestGoDirsStayOutsideTheTree checks that the Go toolchain's directories point
// at the developer's real ones during an isolated run. Derived from the
// redirected HOME, a test that runs the go command downloads every module into
// the throwaway tree, and the read-only module cache then outlives the cleanup.
func TestGoDirsStayOutsideTheTree(t *testing.T) {
	tree := filepath.Clean(os.Getenv("HOME")) + string(filepath.Separator)
	for _, name := range []string{"GOPATH", "GOMODCACHE", "GOCACHE"} {
		v := os.Getenv(name)
		if v == "" {
			t.Errorf("%s is unset, so the go command derives it from the redirected HOME", name)
			continue
		}
		if strings.HasPrefix(filepath.Clean(v)+string(filepath.Separator), tree) {
			t.Errorf("%s is %s, inside the throwaway tree %s", name, v, tree)
		}
	}
}

// TestSettledWatchersWaitsForAClose holds the end-of-run watcher count to what
// it must tell apart: an instance that its owner closes a moment after the last
// test (a web session ending) is not a leak, and one that stays open is. The
// count read 1 for a few milliseconds after the last test of cmd/tuios-web on a
// busy machine, and failed a run that had leaked nothing.
//
// Each case runs in a synctest bubble, whose clock moves only when the test
// waits, so the time settledWatchers returns at is exact.
func TestSettledWatchersWaitsForAClose(t *testing.T) {
	t.Run("closes soon", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			closeAt := start.Add(30 * time.Millisecond)
			count := func() int {
				if time.Now().Before(closeAt) {
					return 4
				}
				return 3
			}
			left := settledWatchers(count, 3, 5*time.Second)
			if took := time.Since(start); left != 0 || took != 30*time.Millisecond {
				t.Errorf("left = %d after %v, want 0 at the close, 30ms", left, took)
			}
		})
	})
	t.Run("stays open", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			left := settledWatchers(func() int { return 4 }, 3, 40*time.Millisecond)
			if took := time.Since(start); left != 1 || took != 40*time.Millisecond {
				t.Errorf("left = %d after %v, want 1 at the end of the 40ms wait: an instance that stays open is a leak", left, took)
			}
		})
	})
	t.Run("already at the start", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			left := settledWatchers(func() int { return 3 }, 3, 5*time.Second)
			if took := time.Since(start); left != 0 || took != 0 {
				t.Errorf("left = %d after %v, want 0 at once", left, took)
			}
		})
	})
}
