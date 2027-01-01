package feed

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// testdata/blog-page.html is a page that names its posts feed twice (once
// relative, once from the root), a comments feed, a feed that is gone, and a
// translation, which is an alternate too but no feed.

const commentsFeed = `<?xml version="1.0" encoding="utf-8"?><feed xmlns="http://www.w3.org/2005/Atom">` +
	`<title>Kommentare zu Kellerfunk</title><entry><title>Re: Folge 1</title><link href="https://example.invalid/c/1"/><id>c-1</id></entry></feed>`

// site serves pages and feeds by path; anything else is a 404.
func site(t *testing.T, pages map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if to, moved := strings.CutPrefix(body, "redirect:"); moved {
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		if strings.Contains(body, "<html") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		} else {
			w.Header().Set("Content-Type", "application/xml")
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func kellerfunk() string {
	return (&server{items: []string{item(1, "Folge 1")}}).document()
}

func blogPage(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/blog-page.html")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAPageNamingOneFeedResolvesToThatFeed(t *testing.T) {
	srv := site(t, map[string]string{
		"/": `<!DOCTYPE html><html><head><title>Kellerfunk</title>` +
			`<link rel="alternate" type="application/rss+xml" title="Folgen" href="/feed.xml"></head><body></body></html>`,
		"/feed.xml": kellerfunk(),
	})
	got, err := Resolve(context.Background(), Sources{HTTP: srv.Client()}, srv.URL+"/")
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != KindRSS || got.URL != srv.URL+"/feed.xml" || got.Title != "Kellerfunk" {
		t.Errorf("resolved to %+v, want the feed the page names", got.Subscription)
	}
	if len(got.Feeds) != 0 || got.Channel != nil {
		t.Errorf("a page with one feed offers a choice: %+v", got)
	}
}

func TestAPageNamingSeveralFeedsOffersEachOneThatAnswers(t *testing.T) {
	srv := site(t, map[string]string{
		"/blog/":              blogPage(t),
		"/blog/feed.xml":      kellerfunk(),
		"/blog/comments.atom": commentsFeed,
	})
	got, err := Resolve(context.Background(), Sources{HTTP: srv.Client()}, srv.URL+"/blog/")
	if err != nil {
		t.Fatal(err)
	}
	want := []Found{
		{Subscription: Subscription{URL: srv.URL + "/blog/feed.xml", Kind: KindRSS, Title: "Kellerfunk"}, Label: "Kellerfunk » Folgen"},
		{Subscription: Subscription{URL: srv.URL + "/blog/comments.atom", Kind: KindRSS, Title: "Kommentare zu Kellerfunk"}, Label: "Kellerfunk » Kommentare"},
	}
	if len(got.Feeds) != len(want) {
		t.Fatalf("offered %+v, want the posts and the comments feed once each", got.Feeds)
	}
	for i := range want {
		f := got.Feeds[i]
		if f.URL != want[i].URL || f.Kind != want[i].Kind || f.Title != want[i].Title || f.Label != want[i].Label {
			t.Errorf("feed %d is %+v, want %+v", i, f, want[i])
		}
	}
	// An app that knows no choice takes the row itself, so it is the first feed.
	if got.URL != want[0].URL || got.Title != want[0].Title {
		t.Errorf("the row itself is %+v, want the first feed", got.Subscription)
	}
}

func TestAPageNamesItsFeedsRelativeToItsBaseAndWhereARedirectLeads(t *testing.T) {
	srv := site(t, map[string]string{
		"/old": "redirect:/news/today",
		"/news/today": `<!DOCTYPE html><html><head><base href="/archiv/">` +
			`<link rel="alternate" type="application/atom+xml" href="feed.atom"></head><body></body></html>`,
		"/archiv/feed.atom": commentsFeed,
	})
	got, err := Resolve(context.Background(), Sources{HTTP: srv.Client()}, srv.URL+"/old")
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != srv.URL+"/archiv/feed.atom" {
		t.Errorf("resolved to %s, want the href read against the page's base", got.URL)
	}

	srv = site(t, map[string]string{
		"/old":        "redirect:/news/today",
		"/news/today": `<html><head><link rel="alternate" type="application/rss+xml" href="rss"></head></html>`,
		"/news/rss":   kellerfunk(),
		"/rss":        "redirect:/nothing-here",
	})
	got, err = Resolve(context.Background(), Sources{HTTP: srv.Client()}, srv.URL+"/old")
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != srv.URL+"/news/rss" {
		t.Errorf("resolved to %s, want the href read against where the redirect led", got.URL)
	}
}

func TestAPageWithoutAFeedGoesToTheLister(t *testing.T) {
	page := `<!DOCTYPE html><html><head><title>Kurzgesagt</title></head><body><p>Videos</p></body></html>`
	srv := site(t, map[string]string{"/kurzgesagt": page, "/leer": page})
	l := &listing{}
	got, err := Resolve(context.Background(), Sources{HTTP: srv.Client(), Lister: l}, srv.URL+"/kurzgesagt")
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != KindChannel || got.URL != srv.URL+"/kurzgesagt" || got.Title != listedTitle {
		t.Errorf("resolved to %+v, want the channel yt-dlp lists", got.Subscription)
	}

	if got, err := Resolve(context.Background(), Sources{HTTP: srv.Client(), Lister: l}, srv.URL+"/leer"); err == nil {
		t.Errorf("a page with no feed and nothing to list resolved to %+v, want no subscription at all", got)
	}
}

func TestAPageWhoseFeedsAllFailIsNoFeed(t *testing.T) {
	srv := site(t, map[string]string{
		"/": `<html><head><link rel="alternate" type="application/rss+xml" href="/gone.xml"></head></html>`,
	})
	_, err := Resolve(context.Background(), Sources{HTTP: srv.Client()}, srv.URL+"/")
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("got %v, want the reason the named feed could not be read", err)
	}
}

func TestAFeedServedAsAWebPageIsStillAFeed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(kellerfunk()))
	}))
	t.Cleanup(srv.Close)
	got, err := Resolve(context.Background(), Sources{HTTP: srv.Client()}, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != srv.URL || got.Title != "Kellerfunk" || len(got.Feeds) != 0 {
		t.Errorf("resolved to %+v", got)
	}
}

func TestOnlyFeedAlternatesAreFeeds(t *testing.T) {
	page := `<html><head>
<link rel="alternate" type="application/json+oembed" href="/oembed">
<link rel="alternate" type="application/rss+xml">
<link rel="stylesheet" type="application/rss+xml" href="/not-alternate.xml">
<link rel="alternate" type="application/atom+xml" href="javascript:alert(1)">
<link rel="alternate" type="application/rss+xml" href="https://elsewhere.example/feed">
</head><body><link rel="alternate" type="application/rss+xml" href="/in-body.xml"></body></html>`
	got := feedLinks(mustURL(t, "https://kellerfunk.example/blog/"), []byte(page))
	if len(got) != 2 || got[0].href != "https://elsewhere.example/feed" || got[1].href != "https://kellerfunk.example/in-body.xml" {
		t.Errorf("found %+v, want the absolute feed and the one in the body", got)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// 224.0.0.1 is further inside the network than the test server, and nothing
// answers there.
func TestAPageCannotSendTheLookupFurtherIntoTheNetwork(t *testing.T) {
	const inside = "http://224.0.0.1/feed"
	srv := site(t, map[string]string{
		"/links": `<html><head><link rel="alternate" type="application/rss+xml" href="` + inside + `"></head></html>`,
		"/moved": "redirect:" + inside,
	})
	for _, path := range []string{"/links", "/moved"} {
		l := &listing{}
		_, err := Resolve(t.Context(), Sources{Lister: l}, srv.URL+path)
		if !errors.Is(err, httpx.ErrRefused) {
			t.Errorf("%s: err = %v, want ErrRefused", path, err)
		}
		if l.calls > 0 {
			t.Errorf("%s: yt-dlp was asked after the refusal", path)
		}
	}
}

func TestOnlyAsManyFeedLinksAreReadAsAreTried(t *testing.T) {
	var page strings.Builder
	page.WriteString(`<base href="https://a.example/` + strings.Repeat("x", maxAddress) + `/">`)
	for i := range 2 * maxDiscovered {
		fmt.Fprintf(&page, `<link rel="alternate" type="application/rss+xml" href="/%d">`, i)
	}
	got := feedLinks(mustURL(t, "https://b.example/"), []byte(page.String()))
	if len(got) != maxDiscovered || got[0].href != "https://b.example/0" {
		t.Errorf("%d links, the first %.40q, want %d without the endless base", len(got), got[0].href, maxDiscovered)
	}
}
