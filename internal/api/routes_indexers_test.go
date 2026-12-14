package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/usenet"
)

// newznabIndexer answers a search with one release whose .nzb it serves, and
// refuses any other key than "nz-key".
func newznabIndexer(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != "nz-key" {
			fmt.Fprint(w, `<?xml version="1.0"?><error code="100" description="Incorrect user credentials"/>`)
			return
		}
		if r.URL.Query().Get("t") == "caps" {
			fmt.Fprint(w, `<?xml version="1.0"?><caps/>`)
			return
		}
		link := srv.URL + "/getnzb/1.nzb?r=nz-key"
		fmt.Fprintf(w, `<?xml version="1.0"?><rss xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/"><channel>`+
			`<item><title>Show.S01E01.1080p</title><link>%s</link><pubDate>Sat, 12 Dec 2026 10:00:00 +0000</pubDate>`+
			`<newznab:attr name="size" value="1234"/></item></channel></rss>`, link)
	})
	mux.HandleFunc("/getnzb/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, realNZB)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func indexerRoutes(t *testing.T, a *app.App) func(method, path string, body any) (int, []byte) {
	t.Helper()
	reg := newRegistry()
	registerIndexers(reg, a)
	mux := http.NewServeMux()
	reg.attach(mux, http.NotFoundHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return func(method, path string, body any) (int, []byte) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var b bytes.Buffer
		_, _ = b.ReadFrom(resp.Body)
		return resp.StatusCode, b.Bytes()
	}
}

func TestAnIndexersKeyIsSealedAndNeverListed(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	send := indexerRoutes(t, a)
	nz := newznabIndexer(t)

	code, out := send(http.MethodPost, "/api/usenet/indexers", map[string]any{"name": "Geek", "url": nz.URL + "?apikey=nz-key", "enabled": true})
	if code != http.StatusOK {
		t.Fatalf("save answered %d: %s", code, out)
	}
	if bytes.Contains(out, []byte("nz-key")) {
		t.Fatalf("the listing carries the key: %s", out)
	}
	rows := a.Settings.Get().UsenetIndexers
	if len(rows) != 1 || rows[0].ID != "127.0.0.1" || strings.Contains(rows[0].URL, "nz-key") || !a.IndexerHasKey(rows[0].ID) {
		t.Fatalf("stored rows = %+v, key stored %v", rows, a.IndexerHasKey("127.0.0.1"))
	}

	// The placeholder tests the stored key, but only at the address it was saved for.
	code, out = send(http.MethodPost, "/api/usenet/indexers/test", map[string]any{"id": rows[0].ID, "name": "Geek", "url": rows[0].URL, "apiKey": "********"})
	if code != http.StatusOK || !bytes.Contains(out, []byte(`"ok":true`)) {
		t.Fatalf("test answered %d: %s", code, out)
	}
	code, out = send(http.MethodPost, "/api/usenet/indexers", map[string]any{"id": rows[0].ID, "name": "Geek", "url": "https://elsewhere.example/api", "apiKey": "********", "enabled": true})
	if code != http.StatusBadRequest {
		t.Fatalf("moving the stored key to another address answered %d: %s", code, out)
	}

	code, _ = send(http.MethodDelete, "/api/usenet/indexers/"+rows[0].ID, nil)
	if code != http.StatusNoContent || len(a.Settings.Get().UsenetIndexers) != 0 || a.IndexerHasKey(rows[0].ID) {
		t.Fatalf("delete answered %d, rows %+v", code, a.Settings.Get().UsenetIndexers)
	}
}

func TestASearchResultIsAddedByItsID(t *testing.T) {
	t.Parallel()
	fake := &torboxUsenet{}
	a := testApp(t)
	send := indexerRoutes(t, a)
	nz := newznabIndexer(t)
	if code, out := send(http.MethodPost, "/api/usenet/indexers", map[string]any{"name": "Geek", "url": nz.URL, "apiKey": "nz-key", "enabled": true}); code != http.StatusOK {
		t.Fatalf("save answered %d: %s", code, out)
	}

	code, out := send(http.MethodGet, "/api/usenet/search?q="+url.QueryEscape("show s01e01")+"&mode=tv", nil)
	if code != http.StatusOK {
		t.Fatalf("search answered %d: %s", code, out)
	}
	if bytes.Contains(out, []byte("nz-key")) || bytes.Contains(out, []byte("getnzb")) {
		t.Fatalf("the search hands out the link: %s", out)
	}
	var found app.IndexerSearch
	if err := json.Unmarshal(out, &found); err != nil {
		t.Fatal(err)
	}
	if len(found.Results) != 1 || found.Results[0].Title != "Show.S01E01.1080p" || found.Results[0].Size != 1234 || len(found.Indexers) != 1 {
		t.Fatalf("search = %s", out)
	}
	id := found.Results[0].ID

	code, out = send(http.MethodPost, "/api/usenet/search/add", map[string]any{"id": id})
	if code != http.StatusServiceUnavailable || !bytes.Contains(out, []byte(`"code":"noUsenet"`)) {
		t.Fatalf("add with nothing to fetch Usenet answered %d: %s", code, out)
	}

	a.SetUsenetServices(usenet.NewTorBox(fake.start(t).URL, "torbox", "tb-key"))
	code, out = send(http.MethodPost, "/api/usenet/search/add", map[string]any{"id": id})
	if code != http.StatusAccepted || !bytes.Contains(out, []byte(`"handedTo":"usenet"`)) {
		t.Fatalf("add answered %d: %s", code, out)
	}
	waitUntil(t, "TorBox to receive the .nzb", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return string(fake.got) == realNZB
	})

	code, out = send(http.MethodPost, "/api/usenet/search/add", map[string]any{"id": "unknown"})
	if code != http.StatusGone || !bytes.Contains(out, []byte(`"code":"resultGone"`)) {
		t.Fatalf("an unknown id answered %d: %s", code, out)
	}
}

func TestASearchWithAFailingIndexerNamesItAndKeepsTheOthers(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	send := indexerRoutes(t, a)
	nz := newznabIndexer(t)
	send(http.MethodPost, "/api/usenet/indexers", map[string]any{"name": "Good", "url": nz.URL, "apiKey": "nz-key", "enabled": true})
	send(http.MethodPost, "/api/usenet/indexers", map[string]any{"name": "Bad", "url": nz.URL, "apiKey": "wrong", "enabled": true})

	_, out := send(http.MethodGet, "/api/usenet/search?q=show", nil)
	var found app.IndexerSearch
	if err := json.Unmarshal(out, &found); err != nil {
		t.Fatal(err)
	}
	if len(found.Results) != 1 || len(found.Failures) != 1 || found.Failures[0].Indexer != "Bad" || found.Failures[0].Code != "refused" {
		t.Fatalf("search = %s", out)
	}
	if bytes.Contains(out, []byte("wrong")) {
		t.Fatalf("the failure carries the key: %s", out)
	}
}
