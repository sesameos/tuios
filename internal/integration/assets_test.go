package integration

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/Gaurav-Gosain/tuios/internal/tarpack"
)

// TestAssetArchiveMatchesFiles holds assets.tar.gz to the files named by
// the generate line in targets.go, read the way gen.go reads them, so the Omarchy
// plugin and Rex's tuios.lua come from integrations/ (where their own tests
// run) with no copy beside them. It fails when a file is edited without go
// generate, which would install the old one.
func TestAssetArchiveMatchesFiles(t *testing.T) {
	src, err := os.ReadFile("targets.go")
	if err != nil {
		t.Fatal(err)
	}
	const directive = "//go:generate go run ../tarpack/gen.go assets.tar.gz "
	var args []string
	for line := range strings.Lines(string(src)) {
		if rest, ok := strings.CutPrefix(line, directive); ok {
			args = strings.Fields(rest)
		}
	}
	if len(args) == 0 {
		t.Fatal("targets.go has no go:generate line for assets.tar.gz")
	}
	files, err := tarpack.Collect(args)
	if err != nil {
		t.Fatal(err)
	}
	packed := assets()
	for _, f := range files {
		want, err := os.ReadFile(f.Path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(packed[f.Name], want) {
			t.Errorf("%s (%s) differs from its copy in the archive; run go generate ./internal/integration", f.Path, f.Name)
		}
	}
	if len(packed) != len(files) {
		t.Errorf("the archive holds %d files and the go:generate line names %d; run go generate ./internal/integration", len(packed), len(files))
	}
}
