package app

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/crawler"
	"github.com/junkerderprovinz/knightloader/internal/resolver/remotefs"
)

const copiedMagnet = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"

func addCopied(t *testing.T, a *App, links ...string) LinkBatch {
	t.Helper()
	b, err := a.AddLinkBatch(links, "", OriginPaste, LinkBatchOptions{ByAdmin: true}.OffClipboard())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAWatchedClipboardAsksBeforeMagnetsAndLinksIntoTheHomeNetwork(t *testing.T) {
	a := newCrawlApp(t, false)
	b := addCopied(t, a, publicFile, lanFile, copiedMagnet)
	if got := urlsOf(a.Tasks()); !slices.Equal(got, []string{publicFile}) {
		t.Errorf("staged %q, want only the public file", got)
	}
	if want := []string{lanFile, copiedMagnet}; !slices.Equal(b.Held, want) {
		t.Errorf("held %q, want %q", b.Held, want)
	}
	if skipped := a.SkippedLinks(); len(skipped) != 0 {
		t.Errorf("a link waiting for an answer is listed as not added: %+v", skipped)
	}

	if _, err := a.AddLinkBatch(b.Held, "", OriginPaste, LinkBatchOptions{ByAdmin: true}); err != nil {
		t.Fatal(err)
	}
	if got := len(a.Tasks()); got != 3 {
		t.Fatalf("%d links in the list after the confirmation, want 3", got)
	}
	if again := addCopied(t, a, lanFile, copiedMagnet); len(again.Held) != 0 || len(again.Listed) != 2 {
		t.Errorf("links already in the list are asked about again: held %q, listed %d", again.Held, len(again.Listed))
	}
}

func TestAMagnetOnACopiedPageIsAskedAbout(t *testing.T) {
	a := newCrawlApp(t, true)
	a.Crawler = &fakeCrawler{yield: []crawler.Result{{URL: publicFile}, {URL: copiedMagnet}}}
	b := addCopied(t, a, "https://203.0.113.9/gallery/2026")
	if len(b.Created) != 1 || !slices.Equal(b.Held, []string{copiedMagnet}) {
		t.Errorf("created %q, held %q, want the file created and the magnet held", urlsOf(b.Created), b.Held)
	}
}

func TestACopiedLinkGetsTheOwnersSessionsOnceTheOwnerStartsIt(t *testing.T) {
	a := trustApp(t)
	b := addCopied(t, a, patreonPost)
	if len(b.Created) != 1 {
		t.Fatalf("created %v", b.Created)
	}
	id := b.Created[0].ID
	if a.maySignIn(id) {
		t.Error("a copied link may use the owner's sessions with nobody asked")
	}
	friends := addedLink(t, a, "https://www.patreon.com/posts/a-post-2")

	a.OwnClipboardLinks(Selection{All: true}, func(t *core.Task) bool { return t.Status == core.StatusCollected })
	if !a.maySignIn(id) {
		t.Error("a copied link the owner started may not use the owner's sessions")
	}
	if a.maySignIn(friends) {
		t.Error("a link somebody else added became the owner's")
	}
}

func addedLink(t *testing.T, a *App, link string) string {
	t.Helper()
	added, err := a.AddLinksWithOptions([]string{link}, "", OriginPaste, LinkBatchOptions{})
	if err != nil || len(added) != 1 {
		t.Fatalf("adding %s = %v, %v", link, added, err)
	}
	return added[0].ID
}

func TestACopiedLinkToAServerWithAStoredLoginIsAskedAbout(t *testing.T) {
	const link = "ftp://nas.example/films/"
	a := newCrawlApp(t, true)
	a.Registry.Register(remotefs.Resolver{Accounts: remotefs.Logins{"nas.example": {Username: "me", Password: "secret"}}})
	a.Crawler = &fakeCrawler{yield: []crawler.Result{{URL: publicFile}, {URL: link}}}
	for _, copied := range []string{link, "https://203.0.113.9/gallery/2026"} {
		if b := addCopied(t, a, copied); !slices.Equal(b.Held, []string{link}) {
			t.Errorf("%s: held %q, want the link to the server", copied, b.Held)
		}
	}
	if got := urlsOf(a.Tasks()); !slices.Equal(got, []string{publicFile}) {
		t.Errorf("staged %q, want only the public file", got)
	}
}
