package workdir

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/collide"
	"github.com/junkerderprovinz/knightloader/internal/webmark"
)

func TestACopyToAnotherDriveKeepsTheInternetMark(t *testing.T) {
	work, dest := t.TempDir(), t.TempDir()
	o := Options{Policy: collide.Rename, Rename: func(string, string) error { return errors.New("another drive") }}
	for name, marked := range map[string]bool{"setup.exe": true, "own.exe": false} {
		src := filepath.Join(work, name)
		write(t, src, "MZ")
		if marked {
			webmark.Set(src)
		}
		res, err := Move(context.Background(), src, dest, o)
		if err != nil {
			t.Fatal(err)
		}
		if got := webmark.Has(res.Path); !res.Copied || got != marked {
			t.Errorf("%s: copied %v, marked %v, want a copy marked %v", name, res.Copied, got, marked)
		}
	}
}
