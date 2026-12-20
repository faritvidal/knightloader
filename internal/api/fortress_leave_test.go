package api

import (
	"net/http"
	"testing"
)

func TestAnInstanceThatLeavesIsGoneFromTheOtherMembers(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	relayURL := ownRelay(t, a, srv.URL)
	secret, words := newWords(t)
	_, loop := arrowLoopOpen(t, relayURL, secret)
	if code, raw := postJSON(t, http.MethodPost, srv.URL+"/api/fortress/join", map[string]string{"phrase": words}); code != http.StatusOK {
		t.Fatalf("join answered %d: %s", code, raw)
	}
	listed := func() bool {
		for _, m := range loop.Members() {
			if m.App.ID == "knightloader" {
				return true
			}
		}
		return false
	}
	waitFor(t, "ArrowLoop to know KnightLoader", listed)

	if code, raw := postJSON(t, http.MethodDelete, srv.URL+"/api/fortress", nil); code != http.StatusOK {
		t.Fatalf("leave answered %d: %s", code, raw)
	}
	if listed() {
		t.Error("ArrowLoop still lists KnightLoader after it left")
	}
}

// The member key is also this instance's place in the fortress, so leaving
// the group on the old phrase beside it keeps the instance the member the
// fortress knows.
func TestLeavingTheOldGroupInAFortressKeepsTheFortressMember(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	ownRelay(t, a, srv.URL)
	phraseGroup(t, a)
	applyRelay(a)
	_, words := newWords(t)
	if code, raw := postJSON(t, http.MethodPost, srv.URL+"/api/fortress/join", map[string]string{"phrase": words}); code != http.StatusOK {
		t.Fatalf("join answered %d: %s", code, raw)
	}
	before := groupID(a)

	if code, raw := postJSON(t, http.MethodDelete, srv.URL+"/api/connect", nil); code != http.StatusNoContent {
		t.Fatalf("leaving the old group answered %d: %s", code, raw)
	}
	if fortressSecret(a) == nil {
		t.Fatal("leaving the old group left the fortress")
	}
	if after := groupID(a); after != before {
		t.Errorf("the instance went into the fortress as %s and is %s after leaving the old group", before, after)
	}
}
