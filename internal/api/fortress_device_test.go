package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/app"
)

// Not parallel: it points unraidFlash, where the template mounts the flash,
// at a folder of its own.
func TestTheServerNameFromTheFlashNamesAnInstanceWithoutOne(t *testing.T) {
	flash := t.TempDir()
	if err := os.MkdirAll(filepath.Join(flash, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(flash, "config", "ident.cfg"), []byte("# Unraid\r\nNAME=\"Tower\"\r\nCOMMENT=\"media\"\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mounted := unraidFlash
	t.Cleanup(func() { unraidFlash = mounted })
	unraidFlash = flash
	srv, a := testServer(t)
	defer srv.Close()
	var v deviceAnswer
	if code := getJSON(t, srv.URL+"/api/fortress", &v); code != http.StatusOK || v.Device != "Tower" {
		t.Errorf("with the flash mounted the fortress reads %d %+v, want Tower", code, v)
	}
	unraidFlash = t.TempDir()
	if code := getJSON(t, srv.URL+"/api/fortress", &v); code != http.StatusOK || v.Device != instanceDisplayName(a) {
		t.Errorf("without ident.cfg the fortress reads %d %+v, want the host's name", code, v)
	}
}

type deviceAnswer struct {
	Device string `json:"device"`
}

func nameInstance(t *testing.T, base, name string) {
	t.Helper()
	if code, raw := postJSON(t, http.MethodPatch, base+"/api/settings", map[string]string{"instanceName": name}); code != http.StatusOK {
		t.Fatalf("naming the instance answered %d: %s", code, raw)
	}
}

// The template runs KnightLoader as 99:100, and the flash keeps ident.cfg for
// root alone, so the name Unraid hands every container has to do.
func TestUnraidsHostnameNamesTheServerWhenTheFlashIsUnreadable(t *testing.T) {
	mounted := unraidFlash
	t.Cleanup(func() { unraidFlash = mounted })
	unraidFlash = t.TempDir()
	t.Setenv("HOST_HOSTNAME", " Tower ")
	srv, _ := testServer(t)
	defer srv.Close()
	var v deviceAnswer
	if code := getJSON(t, srv.URL+"/api/fortress", &v); code != http.StatusOK || v.Device != "Tower" {
		t.Errorf("with HOST_HOSTNAME set the fortress reads %d %+v, want Tower", code, v)
	}
}

func TestTheOtherMembersSeeKnightLoadersLogoAndServerUnderAnyName(t *testing.T) {
	t.Setenv("HOST_HOSTNAME", "Tower")
	srv, a := testServer(t)
	defer srv.Close()
	relayURL := ownRelay(t, a, srv.URL)
	secret, words := newWords(t)
	keeper, _ := backupKeeperIn(t, relayURL, secret)
	if code, raw := postJSON(t, http.MethodPost, srv.URL+"/api/fortress/join", map[string]string{"phrase": words}); code != http.StatusOK {
		t.Fatalf("join answered %d: %s", code, raw)
	}
	nameInstance(t, srv.URL, "Attic")
	loader := memberKey(a).ID()
	waitFor(t, "the backup app to see KnightLoader's logo on Attic at Tower", func() bool {
		for _, m := range keeper.Members() {
			if m.ID == loader && m.Device == "Attic" && m.Host == "Tower" && m.App.Icon == app.Icon {
				return true
			}
		}
		return false
	})
}
