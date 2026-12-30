// Package web exposes the optional local WebUI build and a source-only setup page.
package web

import (
	"archive/zip"
	"bytes"
	"embed"
	"io/fs"
)

//go:generate go run pack.go

// ui.html is always present; ui.zip is generated locally and never tracked.
//
//go:embed ui.*
var assets embed.FS

func SetupPage() []byte {
	page, _ := assets.ReadFile("ui.html")
	return page
}

// DistFS serves files directly from the embedded archive, without extracting to disk.
func DistFS() fs.FS {
	bundle, err := assets.ReadFile("ui.zip")
	if err != nil {
		return nil
	}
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
