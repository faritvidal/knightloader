// Package appimage tells whether the program runs from an AppImage, whose
// runtime starts it from a read-only mount of the file.
package appimage

import (
	"os"
	"path/filepath"
	"strings"
)

// Path returns the AppImage file the program runs from, or "" outside one.
// Every program started below an AppImage inherits its APPIMAGE and APPDIR, so
// the file counts only when this program runs from inside the mount APPDIR
// names.
func Path() string {
	image, mount := os.Getenv("APPIMAGE"), os.Getenv("APPDIR")
	if image == "" || mount == "" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if !within(resolved(exe), resolved(mount)) {
		return ""
	}
	return image
}

func resolved(path string) string {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		return p
	}
	return path
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
