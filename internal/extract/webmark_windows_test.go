package extract

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/extract/extracttest"
	"github.com/junkerderprovinz/knightloader/internal/webmark"
)

func TestEveryUnpackedFileCarriesTheInternetMark(t *testing.T) {
	dir := t.TempDir()
	inner := zipBytes(t, entry{"setup.exe", []byte("MZ")})
	path := write(t, filepath.Join(dir, "release.zip"), zipBytes(t, entry{"tool.exe", []byte("MZ")}, entry{"more.zip", inner}))
	// One file is there already, so its new version takes the replacing path.
	write(t, filepath.Join(dir, "release", "tool.exe"), []byte("old"))

	out, err := Run(context.Background(), Request{Path: path, Depth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Written) < 3 {
		t.Fatalf("wrote %v, want both archives' files", out.Written)
	}
	for _, p := range out.Written {
		if !webmark.Has(p) {
			t.Errorf("%s carries no mark", p)
		}
	}
}

func TestAJoinedFileCarriesTheInternetMark(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "setup.exe.001"), []byte("M"))
	write(t, filepath.Join(dir, "setup.exe.002"), []byte("Z"))
	if _, err := Run(context.Background(), Request{Path: filepath.Join(dir, "setup.exe.001")}); err != nil {
		t.Fatal(err)
	}
	if !webmark.Has(filepath.Join(dir, "setup.exe")) {
		t.Error("the joined file carries no mark")
	}
}

func TestAFileUnrarWroteCarriesTheInternetMark(t *testing.T) {
	withUnrar(t, realUnrar(t))
	dir := t.TempDir()
	paths := extracttest.WriteRarSet(t, dir, "tool", extracttest.RarSet(4096, extracttest.File{Name: "setup.exe", Body: []byte("MZ")}))
	if _, err := Run(context.Background(), Request{Path: paths[0]}); err != nil {
		t.Fatal(err)
	}
	if !webmark.Has(filepath.Join(dir, "tool", "setup.exe")) {
		t.Error("the file carries no mark")
	}
}
