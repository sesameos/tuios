// Package pathroot answers questions about where a path is: whether it is
// inside a folder, whether two paths are one file, and what a leading ~ stands
// for.
package pathroot

import (
	"os"
	"path/filepath"
)

// SameFile reports whether a and b name one file, after links. An empty path,
// or one that cannot be read, names none.
func SameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	fa, err := os.Stat(a)
	if err != nil {
		return false
	}
	fb, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(fa, fb)
}

// CanCreateIn reports whether this user can create a file in dir. It answers
// for the folder, not for a file in it: a read-only file in a writable folder
// can be replaced, and a writable file in a folder owned by root cannot. A
// folder in the Nix store or on a read-only mount answers false.
//
// It tries rather than reading permission bits, because the bits do not
// account for the effective user, for group membership, or for a read-only
// mount. The try makes and removes a hidden file, so callers ask only when a
// write is about to happen or a declared folder is being judged.
func CanCreateIn(dir string) bool {
	f, err := os.CreateTemp(dir, ".tuios-write-check-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// Within reports whether p is root or a path inside it, and returns p relative
// to root. It compares names only: it follows no link and reads nothing from
// disk, so a caller that must not be led out by a symlink resolves both paths
// first.
//
// A name that only starts with two dots, such as "..foo", is inside. The
// usual strings.HasPrefix(rel, "..") test refuses it.
func Within(root, p string) (rel string, ok bool) {
	rel, err := filepath.Rel(root, p)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return rel, true
}
