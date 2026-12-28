package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/newznab"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// The phone app gives up on a call through the relay after 15 seconds
// (mobile/src/api/relayClient.ts). A search with one indexer that never
// answers has to come back before that, or the phone loses the results of
// the indexers that did answer.
func TestAnIndexerSearchAnswersBeforeThePhoneStopsWaiting(t *testing.T) {
	const phoneWait = 15 * time.Second
	const relayMargin = 3 * time.Second
	if indexerTimeout > phoneWait-relayMargin {
		t.Fatalf("a search waits up to %s for a slow indexer, but the phone stops waiting after %s", indexerTimeout, phoneWait)
	}
}

func TestAnIndexersLinkIntoTheHomeNetworkIsNotFetched(t *testing.T) {
	var fetched atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/file.nzb" {
			fetched.Add(1)
			return
		}
		fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0"><channel><item><title>Film</title><guid>1</guid>`+
			`<enclosure url="%s/file.nzb" length="1" type="application/x-nzb"/></item></channel></rss>`, srv.URL)
	}))
	t.Cleanup(srv.Close)
	a := newAccountsTestApp(t)
	slotTestHosts(t, "deepbrid-wired.example")
	seedAccount(t, a, "deepbrid", "", "deepbrid-key")
	a.rewireBackends()
	at := func(address string) {
		t.Helper()
		s := a.Settings.Get()
		s.UsenetIndexers = []settings.UsenetIndexer{{ID: "ix", Name: "Indexer", URL: address, Enabled: true}}
		if _, err := a.ApplySettings(s); err != nil {
			t.Fatal(err)
		}
	}
	at(srv.URL)
	found := a.SearchIndexers(t.Context(), newznab.Query{Text: "film"})
	if len(found.Results) != 1 {
		t.Fatalf("setup: the search found %+v", found)
	}
	id := found.Results[0].ID

	at("https://203.0.113.5")
	if _, err := a.AddIndexerResult(t.Context(), id, ""); err == nil || fetched.Load() != 0 {
		t.Errorf("err = %v after %d requests, want the link of a public indexer refused", err, fetched.Load())
	}
	at(srv.URL)
	if _, _ = a.AddIndexerResult(t.Context(), id, ""); fetched.Load() != 1 {
		t.Error("the link of an indexer in the home network was not fetched")
	}
}
