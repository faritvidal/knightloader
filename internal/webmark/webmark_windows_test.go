package webmark

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/fsretry"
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

func TestTheMarkIsOnTheNameWindowsStores(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"dot.exe.", "space.exe ", "both.exe. ."} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("MZ"), 0o644); err != nil {
			t.Fatal(err)
		}
		Set(path)
		if stored := filepath.Join(dir, strings.TrimRight(name, ". ")); !Has(stored) || !Has(path) {
			t.Errorf("%q carries no mark", name)
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 3 {
		t.Errorf("the folder holds %v, %v", files, err)
	}
}

func TestAMarkFromAnArchiveIsReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.exe")
	if err := os.WriteFile(path, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	stream := path + ":Zone.Identifier"
	if err := os.WriteFile(stream, []byte("[ZoneTransfer]\r\nZoneId=0\r\n[x]\r\nZoneId=3\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	Set(path)
	if b, err := os.ReadFile(stream); err != nil || string(b) != "[ZoneTransfer]\r\nZoneId=3\r\n" {
		t.Errorf("the mark reads %q, %v", b, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "MZ" {
		t.Errorf("the file reads %q, %v", b, err)
	}
}

func TestAMissingFileIsNotCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gone.exe")
	Set(path)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a mark on a missing file: %v", err)
	}
}

func TestAFileRenamedWhileItIsMarkedLeavesNothingUnderItsOldName(t *testing.T) {
	dir := t.TempDir()
	for i := range 400 {
		from := filepath.Join(dir, fmt.Sprintf("%d.part", i))
		if err := os.WriteFile(from, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			Set(from)
		}()
		if err := fsretry.Rename(from, filepath.Join(dir, fmt.Sprintf("%d.txt", i))); err != nil {
			t.Fatal(err)
		}
		<-done
		if _, err := os.Lstat(from); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("a file is back under the old name after %d renames", i+1)
		}
	}
}
