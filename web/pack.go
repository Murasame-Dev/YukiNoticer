//go:build ignore

// Run from web/ after Vite. Use only the Go standard library so the same
// packer also works in the Docker builder and on Windows.
package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"strings"
)

func main() {
	if err := pack(os.DirFS("dist")); err != nil {
		log.Fatal(err)
	}
}

func pack(dist fs.FS) error {
	if info, err := fs.Stat(dist, "index.html"); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("missing dist/index.html; build the WebUI first")
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	// Lexical order and no file timestamps keep identical builds byte-identical.
	err := fs.WalkDir(dist, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if strings.HasPrefix(path.Base(name), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || name == "_headers" || strings.HasSuffix(name, ".map") {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("not a regular asset: %s", name)
		}
		data, err := fs.ReadFile(dist, name)
		if err != nil {
			return err
		}
		file, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		return err
	})
	if err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := os.WriteFile("ui.zip", out.Bytes(), 0644); err != nil {
		return err
	}
	fmt.Printf("Packed WebUI: web/ui.zip (%d bytes)\n", out.Len())
	return nil
}
