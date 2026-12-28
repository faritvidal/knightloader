package newznab

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

const feedHead = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/"><channel>`

const nzbBody = `<?xml version="1.0"?><nzb xmlns="http://www.newzbin.com/DTD/2003/nzb"><file subject="a"><segments><segment number="1">x@y</segment></segments></file></nzb>`

// indexer is a Newznab feed that answers searches with items, where BASE in an
// item becomes the server's own address, and serves an .nzb under /getnzb/.
type indexer struct {
	*httptest.Server
	items []string
	asked atomic.Value
	delay time.Duration
}

func newIndexer(t *testing.T, items ...string) *indexer {
	t.Helper()
	ix := &indexer{items: items}
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		ix.asked.Store(r.URL.Query())
		if ix.delay > 0 {
			select {
			case <-time.After(ix.delay):
			case <-r.Context().Done():
				return
			}
		}
		if r.URL.Query().Get("apikey") != "secret-key" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `<?xml version="1.0"?><error code="100" description="Incorrect user credentials"/>`)
			return
		}
		if r.URL.Query().Get("t") == "caps" {
			fmt.Fprint(w, `<?xml version="1.0"?><caps><searching><search available="yes"/></searching></caps>`)
			return
		}
		fmt.Fprint(w, feedHead)
		for _, it := range ix.items {
			fmt.Fprint(w, strings.ReplaceAll(it, "BASE", ix.URL))
		}
		fmt.Fprint(w, `</channel></rss>`)
	})
	mux.HandleFunc("/getnzb/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("r") != "secret-key" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		fmt.Fprint(w, nzbBody)
	})
	ix.Server = httptest.NewServer(mux)
	t.Cleanup(ix.Close)
	return ix
}

func (ix *indexer) query() map[string][]string {
	v, _ := ix.asked.Load().(url.Values)
	return v
}

func item(title, id string, size int64, pub string, grabs int) string {
	return fmt.Sprintf(`<item><title>%s</title><guid>BASE/details/%s</guid><link>BASE/getnzb/%s.nzb?i=1&amp;r=secret-key</link>`+
		`<pubDate>%s</pubDate><enclosure url="BASE/getnzb/%s.nzb?i=1&amp;r=secret-key" length="%d" type="application/x-nzb"/>`+
		`<newznab:attr name="size" value="%d"/><newznab:attr name="grabs" value="%d"/></item>`,
		title, id, id, pub, id, size, size, grabs)
}

func TestASearchReadsTitleSizeDateAndGrabs(t *testing.T) {
	ix := newIndexer(t, item("Show.S01E01.1080p.WEB", "a1", 1500000000, "Sat, 12 Dec 2026 10:00:00 +0000", 42))
	c := New(Indexer{ID: "geek", Name: "Geek", URL: ix.URL, APIKey: "secret-key"}, nil)
	got, err := c.Search(context.Background(), Query{Text: "show s01e01"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("results = %+v, want one", got)
	}
	r := got[0]
	want := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	if r.Title != "Show.S01E01.1080p.WEB" || r.Size != 1500000000 || !r.Published.Equal(want) ||
		r.Grabs == nil || *r.Grabs != 42 || r.Indexer != "Geek" || r.IndexerID != "geek" {
		t.Fatalf("result = %+v", r)
	}
	if r.ID == "" || strings.Contains(r.ID, "secret") {
		t.Fatalf("id = %q, want an opaque one", r.ID)
	}
	if !strings.HasSuffix(r.Link(), "/getnzb/a1.nzb?i=1&r=secret-key") {
		t.Fatalf("link = %q", r.Link())
	}
}

func TestTheAPIPathIsAddedWhenTheAddressLacksIt(t *testing.T) {
	ix := newIndexer(t)
	for _, addr := range []string{ix.URL, ix.URL + "/", ix.URL + "/api", ix.URL + "/api/"} {
		c := New(Indexer{Name: "x", URL: addr, APIKey: "secret-key"}, nil)
		if _, err := c.Search(context.Background(), Query{Text: "a"}); err != nil {
			t.Errorf("%s: %v", addr, err)
		}
	}
}

func TestTheModeAndCategoriesGoIntoTheQuery(t *testing.T) {
	ix := newIndexer(t)
	c := New(Indexer{Name: "x", URL: ix.URL, APIKey: "secret-key"}, nil)
	for _, tc := range []struct {
		q       Query
		t, cat  string
		hasText bool
	}{
		{Query{Text: "a"}, "search", "", true},
		{Query{Text: "a", Mode: ModeTV}, "tvsearch", "", true},
		{Query{Text: "a", Mode: ModeMovie}, "movie", "", true},
		{Query{Text: "a", Categories: []int{3000, 3010}}, "search", "3000,3010", true},
	} {
		if _, err := c.Search(context.Background(), tc.q); err != nil {
			t.Fatal(err)
		}
		q := ix.query()
		if got := first(q["t"]); got != tc.t {
			t.Errorf("%+v: t = %q, want %q", tc.q, got, tc.t)
		}
		if got := first(q["cat"]); got != tc.cat {
			t.Errorf("%+v: cat = %q, want %q", tc.q, got, tc.cat)
		}
		if first(q["q"]) != "a" || first(q["extended"]) != "1" {
			t.Errorf("%+v: query = %v", tc.q, q)
		}
	}
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

func TestAWrongKeyIsARefusalThatKeepsTheKeyOut(t *testing.T) {
	ix := newIndexer(t)
	c := New(Indexer{Name: "Geek", URL: ix.URL, APIKey: "wrong-key"}, nil)
	_, err := c.Search(context.Background(), Query{Text: "a"})
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeRefused || e.Detail != "Incorrect user credentials" || e.Indexer != "Geek" {
		t.Fatalf("err = %#v", err)
	}
	if strings.Contains(err.Error(), "wrong-key") {
		t.Fatalf("the error %q carries the key", err)
	}
}

func TestAnUnreachableIndexerKeepsItsAddressOutOfTheError(t *testing.T) {
	ix := newIndexer(t)
	addr := ix.URL
	ix.Close()
	c := New(Indexer{Name: "Geek", URL: addr, APIKey: "secret-key"}, nil)
	_, err := c.Search(context.Background(), Query{Text: "a"})
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeUnreachable {
		t.Fatalf("err = %#v", err)
	}
	if strings.Contains(err.Error(), "secret-key") || strings.Contains(err.Error(), "apikey") {
		t.Fatalf("the error %q carries the request's address", err)
	}
}

func TestAnAnswerThatIsNoFeedIsSaidSo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html><body>Login</body></html>")
	}))
	defer srv.Close()
	_, err := New(Indexer{Name: "x", URL: srv.URL}, nil).Search(context.Background(), Query{Text: "a"})
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeNotNewznab {
		t.Fatalf("err = %#v", err)
	}
}

func TestCapsTestsAddressAndKey(t *testing.T) {
	ix := newIndexer(t)
	if err := New(Indexer{Name: "x", URL: ix.URL, APIKey: "secret-key"}, nil).Caps(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := New(Indexer{Name: "x", URL: ix.URL, APIKey: "nope"}, nil).Caps(context.Background()); err == nil {
		t.Fatal("a wrong key passed the test")
	}
}

func TestOneFailingIndexerLeavesTheOthersResults(t *testing.T) {
	good := newIndexer(t,
		item("Old.Release", "o", 10, "Thu, 10 Dec 2026 10:00:00 +0000", 1),
		item("New.Release", "n", 20, "Sat, 12 Dec 2026 10:00:00 +0000", 2))
	other := newIndexer(t, item("Middle.Release", "m", 30, "Fri, 11 Dec 2026 10:00:00 +0000", 3))
	bad := newIndexer(t)
	results, failures := SearchAll(context.Background(), []*Client{
		New(Indexer{ID: "good", Name: "Good", URL: good.URL, APIKey: "secret-key"}, nil),
		New(Indexer{ID: "bad", Name: "Bad", URL: bad.URL, APIKey: "nope"}, nil),
		New(Indexer{ID: "other", Name: "Other", URL: other.URL, APIKey: "secret-key"}, nil),
	}, Query{Text: "release"}, 5*time.Second)
	var titles []string
	for _, r := range results {
		titles = append(titles, r.Title)
	}
	if strings.Join(titles, ",") != "New.Release,Middle.Release,Old.Release" {
		t.Fatalf("titles = %v, want the newest first across both indexers", titles)
	}
	if len(failures) != 1 || failures[0].Indexer != "Bad" || failures[0].Code != CodeRefused {
		t.Fatalf("failures = %+v", failures)
	}
}

func TestASlowIndexerTimesOutAlone(t *testing.T) {
	slow := newIndexer(t, item("Slow", "s", 1, "Sat, 12 Dec 2026 10:00:00 +0000", 0))
	slow.delay = 2 * time.Second
	fast := newIndexer(t, item("Fast", "f", 1, "Sat, 12 Dec 2026 10:00:00 +0000", 0))
	start := time.Now()
	results, failures := SearchAll(context.Background(), []*Client{
		New(Indexer{Name: "Slow", URL: slow.URL, APIKey: "secret-key"}, nil),
		New(Indexer{Name: "Fast", URL: fast.URL, APIKey: "secret-key"}, nil),
	}, Query{Text: "x"}, 200*time.Millisecond)
	if time.Since(start) > 1500*time.Millisecond {
		t.Fatal("the search waited for the slow indexer")
	}
	if len(results) != 1 || results[0].Title != "Fast" {
		t.Fatalf("results = %+v", results)
	}
	if len(failures) != 1 || failures[0].Code != CodeTimeout || failures[0].Indexer != "Slow" {
		t.Fatalf("failures = %+v", failures)
	}
}

func TestFetchNZBTakesAnNZBAndRefusesAnythingElse(t *testing.T) {
	ix := newIndexer(t, item("A", "a", 1, "Sat, 12 Dec 2026 10:00:00 +0000", 0))
	c := New(Indexer{Name: "Geek", URL: ix.URL, APIKey: "secret-key"}, nil)
	rs, err := c.Search(context.Background(), Query{Text: "a"})
	if err != nil || len(rs) != 1 {
		t.Fatal(rs, err)
	}
	b, err := c.FetchNZB(context.Background(), rs[0].Link())
	if err != nil || !strings.Contains(string(b), "<nzb") {
		t.Fatalf("FetchNZB = %q, %v", b, err)
	}

	_, err = c.FetchNZB(context.Background(), ix.URL+"/getnzb/a.nzb?r=wrong")
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeStatus || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("err = %#v", err)
	}

	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html>please log in</html>")
	}))
	defer page.Close()
	_, err = c.FetchNZB(context.Background(), page.URL+"/x?apikey=k")
	if !errors.As(err, &e) || e.Code != CodeNotNZB {
		t.Fatalf("err = %#v", err)
	}
}

func TestRememberedResultsAreFoundByIDUntilTheyExpire(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	hits := NewHits(time.Hour, 2)
	hits.now = func() time.Time { return now }
	a := Result{ID: "a", Title: "A"}
	b := Result{ID: "b", Title: "B"}
	c := Result{ID: "c", Title: "C"}
	hits.Remember([]Result{a, b})
	if r, ok := hits.Find("a"); !ok || r.Title != "A" {
		t.Fatalf("Find(a) = %+v, %v", r, ok)
	}
	hits.Remember([]Result{c})
	if _, ok := hits.Find("a"); ok {
		t.Fatal("the oldest result outlived the cap")
	}
	now = now.Add(61 * time.Minute)
	if _, ok := hits.Find("c"); ok {
		t.Fatal("a result outlived its hour")
	}
}

func TestAPublicIndexersLinkIntoTheHomeNetworkIsNotFetched(t *testing.T) {
	inside := newIndexer(t)
	c := New(Indexer{Name: "x", URL: "https://203.0.113.5"}, nil)
	_, err := c.FetchNZB(t.Context(), inside.URL+"/getnzb/a.nzb")
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(e.Detail, httpx.ErrRefused.Error()) {
		t.Errorf("err = %v, want the address refused", err)
	}
}

func TestARefusalThatQuotesTheKeyIsShownWithoutIt(t *testing.T) {
	const key = "a key/1"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<error code="100" description="no user %s for ?%s"/>`, key, html.EscapeString(r.URL.RawQuery))
	}))
	defer srv.Close()
	_, err := New(Indexer{Name: "x", URL: srv.URL, APIKey: key}, nil).Search(t.Context(), Query{Text: "a"})
	if err == nil || strings.Contains(err.Error(), key) || strings.Contains(err.Error(), url.QueryEscape(key)) {
		t.Errorf("err = %v, want a refusal without the key", err)
	}
}

func TestOneAnswerGivesNoMoreResultsThanAnyIndexerSends(t *testing.T) {
	ix := newIndexer(t, strings.Repeat(item("A", "a", 1, "", 0), maxResults+1))
	rs, err := New(Indexer{Name: "x", URL: ix.URL, APIKey: "secret-key"}, nil).Search(t.Context(), Query{Text: "a"})
	if err != nil || len(rs) != maxResults {
		t.Errorf("%d results, %v, want %d", len(rs), err, maxResults)
	}
}
