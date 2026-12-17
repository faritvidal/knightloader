package backup

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

func TestABackupPasswordIsKeptSealedWithTheAppKey(t *testing.T) {
	dir := t.TempDir()
	key, _ := appkey.Generate()
	l := OpenLock(dir, key)
	if l.On() {
		t.Fatal("a new install locks its backups")
	}
	if err := l.Set("open sesame"); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, LockFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "open sesame") {
		t.Errorf("the password is kept in the clear: %s", raw)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(filepath.Join(dir, LockFile)); info.Mode().Perm() != 0o600 {
			t.Errorf("the file is readable as %v", info.Mode().Perm())
		}
	}

	again := OpenLock(dir, key)
	if got, err := again.Password(); !again.On() || err != nil || got != "open sesame" {
		t.Errorf("the password reads back as %q, %v", got, err)
	}
}

func TestWithoutAnAppKeyTheBackupPasswordStaysInTheDataFolderAlone(t *testing.T) {
	dir := t.TempDir()
	if err := OpenLock(dir, nil).Set("open sesame"); err != nil {
		t.Fatal(err)
	}
	if got, err := OpenLock(dir, nil).Password(); err != nil || got != "open sesame" {
		t.Errorf("the password reads back as %q, %v", got, err)
	}
	if slices.Contains(StateFiles, LockFile) {
		t.Error("the backup password is one of the files a backup carries")
	}
}

func TestAKeySetLaterSealsTheBackupPassword(t *testing.T) {
	dir := t.TempDir()
	if err := OpenLock(dir, nil).Set("open sesame"); err != nil {
		t.Fatal(err)
	}
	key, _ := appkey.Generate()
	if got, err := OpenLock(dir, key).Password(); err != nil || got != "open sesame" {
		t.Fatalf("the password reads back as %q, %v", got, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, LockFile)); strings.Contains(string(raw), "open sesame") {
		t.Errorf("the password stays in the clear under a key: %s", raw)
	}
}

func TestAnEmptyPasswordUnlocksTheBackups(t *testing.T) {
	dir := t.TempDir()
	l := OpenLock(dir, nil)
	if err := l.Set("open sesame"); err != nil {
		t.Fatal(err)
	}
	if err := l.Set(""); err != nil {
		t.Fatal(err)
	}
	if got, err := l.Password(); l.On() || got != "" || err != nil {
		t.Errorf("after clearing it reads %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, LockFile)); !os.IsNotExist(err) {
		t.Errorf("the file stays after clearing: %v", err)
	}
	if err := l.Set(""); err != nil {
		t.Errorf("clearing twice: %v", err)
	}
}

func TestABackupPasswordDoesNotOpenUnderAnotherKey(t *testing.T) {
	dir := t.TempDir()
	key, _ := appkey.Generate()
	other, _ := appkey.Generate()
	if err := OpenLock(dir, key).Set("open sesame"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []*appkey.Key{other, nil} {
		l := OpenLock(dir, k)
		if got, err := l.Password(); err == nil || got != "" {
			t.Errorf("it opened as %q", got)
		}
		if !l.On() {
			t.Error("a password that does not open reads as none")
		}
	}
}
