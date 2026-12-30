// Package web exposes the prebuilt UI without a Node.js runtime or a local dist directory.
package web

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"io/fs"
)

//go:generate go run pack.go

//go:embed ui.zip
var bundle []byte

// DistFS serves files directly from the embedded archive, without extracting to disk.
func DistFS() fs.FS {
	reader, err := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
	if err != nil {
		return nil
	}
	return reader
}

func HasBuiltUI() bool {
	ui := DistFS()
	if ui == nil {
		return false
	}
	info, err := fs.Stat(ui, "index.html")
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}
