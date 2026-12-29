package webmark

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAMarkedFileComesFromTheInternetAndKeepsItsTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup & more.exe")
	if err := os.WriteFile(path, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2020, 5, 4, 3, 2, 1, 0, time.UTC)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
	if Has(path) {
		t.Fatal("a fresh file carries the mark")
	}
	Set(path)
	if b, err := os.ReadFile(path + ":Zone.Identifier"); err != nil || string(b) != "[ZoneTransfer]\r\nZoneId=3\r\n" {
		t.Fatalf("the mark reads %q, %v", b, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(when) || info.Size() != 2 {
		t.Errorf("the marked file is %d bytes from %v", info.Size(), info.ModTime())
	}
}

func TestAReadOnlyFileIsMarkedAndStaysReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.exe")
	if err := os.WriteFile(path, []byte("MZ"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o666) })
	Set(path)
	if !Has(path) {
		t.Error("the file carries no mark")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o200 != 0 {
		t.Errorf("the file is writable: %v, %v", info.Mode(), err)
	}
}

func TestAMissingFileIsNotCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gone.exe")
	Set(path)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a mark on a missing file: %v", err)
	}
}
