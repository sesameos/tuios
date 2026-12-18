//go:build ignore

// gen.go packs files into a gzipped tar archive. Run it from a package's
// go:generate line:
//
//	go run ../tarpack/gen.go OUT.tar.gz PATH...
//
// The paths are read as tarpack.Collect reads them: a pattern, a folder, or
// NAME=PATH to store a folder from elsewhere under NAME. The archive is
// deterministic: names in order, no times, no owners, so the same files give
// the same bytes on the same Go version.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"log"
	"os"

	"github.com/Gaurav-Gosain/tuios/internal/tarpack"
)

func main() {
	if len(os.Args) < 3 {
		log.Fatal("usage: gen.go OUT.tar.gz PATH...")
	}
	files, err := tarpack.Collect(os.Args[2:])
	if err != nil {
		log.Fatal(err)
	}

	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		log.Fatal(err)
	}
	tw := tar.NewWriter(zw)
	for _, f := range files {
		data, err := os.ReadFile(f.Path)
		if err != nil {
			log.Fatal(err)
		}
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     f.Name,
			Mode:     0o644,
			Size:     int64(len(data)),
			Format:   tar.FormatUSTAR,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			log.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			log.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(os.Args[1], buf.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}
