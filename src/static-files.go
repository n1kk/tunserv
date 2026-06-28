package main

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed static
var staticFiles embed.FS

func staticFs() fs.FS {
	if buildMode != "release" {
		// resolve dev path relative to executable
		if exe, err := os.Executable(); err == nil {
			if resolved, err := filepath.EvalSymlinks(exe); err == nil {
				staticDir := filepath.Join(filepath.Dir(resolved), "../src/static")
				return os.DirFS(staticDir)
			}
		}
	}
	return staticFiles
}
