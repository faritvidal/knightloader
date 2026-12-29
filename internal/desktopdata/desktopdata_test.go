package desktopdata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKLDataNamesTheDataFolder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KL_DATA", dir)
	if got := Dir("KnightLoader Test"); got != dir {
		t.Fatalf("Dir = %q, want %q", got, dir)
	}
}

func TestTheDataFolderIsNamedAfterTheProduct(t *testing.T) {
	base, err := os.UserConfigDir()
	if err != nil {
		t.Skipf("no config folder here: %v", err)
	}
	t.Setenv("KL_DATA", "")
	if got, want := Dir("KnightLoader Test"), filepath.Join(base, "KnightLoader Test"); got != want {
		t.Fatalf("Dir = %q, want %q", got, want)
	}
}
