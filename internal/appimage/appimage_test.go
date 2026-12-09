package appimage

import (
	"os"
	"path/filepath"
	"testing"
)

// insideTheMount points APPDIR at the folder the test binary runs from, as the
// runtime does for the program it starts from its mount.
func insideTheMount(t *testing.T) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPDIR", filepath.Dir(exe))
}

func TestTheRuntimeNamesTheFile(t *testing.T) {
	insideTheMount(t)
	t.Setenv("APPIMAGE", "/home/jane doe/Apps/KnightLoader.AppImage")
	if got := Path(); got != "/home/jane doe/Apps/KnightLoader.AppImage" {
		t.Errorf("Path() = %q inside an AppImage", got)
	}
}

func TestOutsideAnAppImageThereIsNoFile(t *testing.T) {
	t.Setenv("APPIMAGE", "")
	t.Setenv("APPDIR", "")
	if got := Path(); got != "" {
		t.Errorf("Path() = %q outside an AppImage", got)
	}
}

// A program started from a terminal inside another AppImage inherits that
// AppImage's variables, but runs from a folder outside its mount.
func TestAnotherAppImagesVariablesAreNotThisProgramsFile(t *testing.T) {
	t.Setenv("APPIMAGE", "/home/jane/Applications/Editor.AppImage")
	t.Setenv("APPDIR", t.TempDir())
	if got := Path(); got != "" {
		t.Errorf("Path() = %q for a program outside the AppImage's mount", got)
	}
}

func TestAnAppImageWithoutItsMountIsNotThisProgramsFile(t *testing.T) {
	t.Setenv("APPIMAGE", "/home/jane/Applications/Editor.AppImage")
	t.Setenv("APPDIR", "")
	if got := Path(); got != "" {
		t.Errorf("Path() = %q without APPDIR", got)
	}
}
