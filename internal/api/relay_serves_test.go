package api

import (
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	kitfortress "github.com/junkerderprovinz/parleyport/kit/fortress"

	"github.com/junkerderprovinz/knightloader/internal/federation"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// The group on the phrase before a change dials the relay this instance
// serves for the members that have not followed yet, so the relay admits it
// as long as that phrase is kept.
func TestTheServedRelayAdmitsTheGroupOnThePhraseBeforeAChange(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	old := phraseGroup(t, a)
	next, _ := newWords(t)
	if err := keepNewPhrase(a, next, time.Now()); err != nil {
		t.Fatal(err)
	}
	if !servesKey(a, federation.Domain.GroupKey(next)) {
		t.Fatal("the relay turns away the group on the new phrase")
	}
	if !servesKey(a, federation.Domain.GroupKey(old)) {
		t.Error("the relay turns away the group on the phrase before the change")
	}

	forgetPreviousPhrase(a)
	if servesKey(a, federation.Domain.GroupKey(old)) {
		t.Error("the relay admits a phrase that is no longer kept")
	}
}

func TestTheServedRelayAdmitsTheFortressOnThePhraseBeforeAChange(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	old, _ := newWords(t)
	next, _ := newWords(t)
	if err := a.Accounts.Set(federation.FortressAccount, hex.EncodeToString(old)); err != nil {
		t.Fatal(err)
	}
	changing.Store(a, true)
	err := fortressKeeper{a}.Keep(next)
	changing.Delete(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{kitfortress.Domain.GroupKey(old), federation.Domain.GroupKey(old)} {
		if !servesKey(a, key) {
			t.Errorf("the relay turns away %s, a key of the fortress phrase before the change", key[:8])
		}
	}
}

// Admit is asked only when a socket joins, so the members already on the
// relay are dropped once this instance stops serving their group.
func TestTheServedRelayDropsTheGroupItStopsServing(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, base string){
		"leaving the group": func(t *testing.T, base string) {
			if code, raw := postJSON(t, http.MethodDelete, base+"/api/connect", nil); code != http.StatusNoContent {
				t.Fatalf("leaving answered %d: %s", code, raw)
			}
		},
		"switching the relay off": func(t *testing.T, base string) {
			if code, cfg := putRelayConfig(t, base, `{"relayUrl":"","serve":false}`); code != http.StatusOK {
				t.Fatalf("PUT /api/relay/config = %d %+v", code, cfg)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv, a := testServer(t)
			defer srv.Close()
			secret := phraseGroup(t, a)
			if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"","mode":"off","serve":true}`); code != http.StatusOK || !put.Serve {
				t.Fatalf("PUT /api/relay/config = %d %+v", code, put)
			}
			x := fixedSibling(t, srv.URL, secret, "x")
			fixedSibling(t, srv.URL, secret, "y")
			waitFor(t, "the two members to meet on the relay", func() bool { return len(x.Siblings()) == 1 })

			change(t, srv.URL)
			waitFor(t, "the relay to drop the members", func() bool { return len(x.Siblings()) == 0 })
		})
	}
}

func TestTheServedRelayGoesByAnotherRelaysNameOnlyWhileTheGroupDialsThat(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	names := func(mode string) []string {
		cfg := a.Settings.Get()
		cfg.RelayMode, cfg.RelayURL = mode, "https://relay.example"
		if _, err := a.Settings.Set(cfg); err != nil {
			t.Fatal(err)
		}
		return relayNames(a, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/relay/connect", nil))
	}
	if got := names(settings.RelayModeOwn); !slices.Contains(got, "relay.example") {
		t.Errorf("on the own relay the names are %v", got)
	}
	if got := names(settings.RelayModeProject); slices.Contains(got, "relay.example") {
		t.Errorf("on the project's relay the names are %v", got)
	}
}
