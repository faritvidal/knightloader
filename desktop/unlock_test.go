package main

import (
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
)

func TestAStartTakesOnlyTheKeyItsFolderWraps(t *testing.T) {
	dir := t.TempDir()
	key, _ := appkey.Generate()
	if err := masterkey.Wrap(dir, "long enough", key, masterkey.DefaultLockAfter); err != nil {
		t.Fatal(err)
	}
	got, err := readHandedKey(strings.NewReader(key.Hex()+"\n"), dir)
	if err != nil || got.Hex() != key.Hex() {
		t.Fatalf("the handed key was refused: %v", err)
	}
	other, _ := appkey.Generate()
	if _, err := readHandedKey(strings.NewReader(other.Hex()+"\n"), dir); err == nil {
		t.Fatal("a key the folder does not wrap was taken")
	}
	if _, err := readHandedKey(strings.NewReader(""), dir); err == nil {
		t.Fatal("a start without a key on its input went ahead")
	}
}
