// Package tarpack reads the gzipped tar archives gen.go writes, for text a
// package embeds and rarely reads. Each archive is unpacked on first use, so a
// program that never reads it pays only for the bytes in the file.
package tarpack

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
)

// Unpack returns every file in the archive, by the name gen.go stored. It
// fails on an archive that is cut short or is not gzip.
func Unpack(archive []byte) (map[string][]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(zr)
	files := map[string][]byte{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		files[h.Name] = data
	}
}

// File is one file of an archive: Name is what the archive stores, Path where
// gen.go reads it.
type File struct {
	Name, Path string
}

// Collect returns the files gen.go packs for its PATH arguments, in name
// order. A path may be a pattern such as *.json, and a folder adds every file
// under it. A file is stored under its path relative to the current folder,
// or, for an argument NAME=PATH, under NAME in place of PATH, so a package can
// embed a folder that lives elsewhere in the repository without a copy. Two
// files stored under one name are an error.
func Collect(args []string) ([]File, error) {
	var files []File
	for _, arg := range args {
		name, src, renamed := strings.Cut(arg, "=")
		if !renamed {
			src = arg
		}
		roots, err := filepath.Glob(src)
		if err != nil || len(roots) == 0 {
			roots = []string{src}
		}
		for _, root := range roots {
			err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				stored := filepath.ToSlash(p)
				if renamed {
					rel, err := filepath.Rel(src, p)
					if err != nil {
						return err
					}
					stored = path.Join(name, filepath.ToSlash(rel))
				}
				files = append(files, File{Name: stored, Path: p})
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	for i := 1; i < len(files); i++ {
		if files[i].Name == files[i-1].Name {
			return nil, errfmt.Errorf("%s and %s are both stored as %s", files[i-1].Path, files[i].Path, files[i].Name)
		}
	}
	return files, nil
}
