package pathroot

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCanCreateInAnswersForTheFolderNotTheFile. A binary update renames over
// its target and a declared plugin folder is judged by whether install could
// write there, so both need the folder's answer: a read-only file inside a
// writable folder can still be replaced.
//
// Negative control: test the file's permission bits instead and this fails on
// the read-only file.
func TestCanCreateInAnswersForTheFolderNotTheFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a mode 0500 directory")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tuios"), []byte("old"), 0o400); err != nil {
		t.Fatal(err)
	}
	if !CanCreateIn(dir) {
		t.Error("a writable folder holding a read-only file was reported unwritable")
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	if CanCreateIn(locked) {
		t.Error("a folder this user cannot write to was reported writable")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("the check left files behind: %d entries, want 2", len(entries))
	}
}
