// Package confdirs names the folders tuios reads a kind of file from, such as
// themes or harness manifests, and the one it writes to. A system or Nix
// configuration puts files in a folder of $XDG_CONFIG_DIRS, read-only, and
// the person's own folder under $XDG_CONFIG_HOME wins over it.
package confdirs

import (
	"path/filepath"
	"slices"

	"github.com/adrg/xdg"
)

// Read is the folders that hold sub under tuios, lowest precedence first:
// each $XDG_CONFIG_DIRS folder from the last to the first, then
// $XDG_CONFIG_HOME. A caller that reads them in order and lets a later file
// replace an earlier one with the same id gives the person's own files the
// last word. A folder that is not there is listed too; reading it finds
// nothing.
func Read(sub string) []string {
	var out []string
	for _, dir := range slices.Backward(xdg.ConfigDirs) {
		if dir != "" {
			out = append(out, filepath.Join(dir, "tuios", sub))
		}
	}
	return append(out, Write(sub))
}

// Write is the folder tuios writes sub to: $XDG_CONFIG_HOME/tuios/sub. It is
// not created here; a writer makes it when it writes.
func Write(sub string) string {
	return filepath.Join(xdg.ConfigHome, "tuios", sub)
}
