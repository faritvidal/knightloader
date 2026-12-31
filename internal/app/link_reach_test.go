package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/cnl"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/crawler"
	"github.com/junkerderprovinz/knightloader/internal/engine"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/remotefs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
	"github.com/junkerderprovinz/knightloader/internal/testenv"
)

// publicFile and lanFile are the two links a stranger's list mixes.
const (
	publicFile = "https://203.0.113.9/film.bin"
	lanFile    = "http://192.168.1.1/config.bin"
)

func urlsOf(tasks []*core.Task) []string {
	var out []string
	for _, t := range tasks {
		out = append(out, t.URL)
	}
	return out
}

func onlyThePublicFile(t *testing.T, a *App) {
	t.Helper()
	if got := urlsOf(a.Tasks()); !slices.Equal(got, []string{publicFile}) {
		t.Errorf("staged %q, want only the public file", got)
	}
	skipped := a.SkippedLinks()
	if len(skipped) != 1 || skipped[0].Kind != "network" {
		t.Errorf("skipped = %+v, want the link into the home network", skipped)
	}
}

func TestAClickNLoadLinkIntoTheHomeNetworkIsNotAdded(t *testing.T) {
	a := newCrawlApp(t, false)
	a.AddLinksCnL([]string{publicFile, lanFile}, "Site", nil, "")
	onlyThePublicFile(t, a)
}

func TestAPageAtHomeLeadsNoFurtherInThanWhoeverSentIt(t *testing.T) {
	a := newCrawlApp(t, false)
	a.AddPageContainer([]string{publicFile, lanFile}, "Site", "http://192.168.1.20:8080", &publicOnly)
	onlyThePublicFile(t, a)
}

func TestAPageLeadsIntoTheHomeNetworkOnlyFromAnAddressNoOutsiderCanPublish(t *testing.T) {
	if httpx.LimitOfHost(t.Context(), testenv.ReboundName) == httpx.ScopePublic {
		t.Fatalf("setup: %s does not lead to this machine", testenv.ReboundName)
	}
	for page, want := range map[string]httpx.Scope{
		"":                                      httpx.ScopePublic,
		"null":                                  httpx.ScopePublic,
		"https://203.0.113.9":                   httpx.ScopePublic,
		"http://" + testenv.ReboundName + ":80": httpx.ScopePublic,
		"http://192.168.1.20:8080":              httpx.ScopeLocal,
	} {
		if got := pageScope(page); got != want {
			t.Errorf("a page at %q leads as far inside as %v, want %v", page, got, want)
		}
	}
	if pageScope("http://localhost:8080") == httpx.ScopePublic {
		t.Error("a page on this machine cannot lead into the home network")
	}
}

func TestAContainersLinkIntoTheHomeNetworkIsNotAdded(t *testing.T) {
	a := newCrawlApp(t, false)
	a.AddResolvedLinksFrom([]resolver.Result{{DirectURL: publicFile}, {DirectURL: lanFile}}, "Release", OriginContainer)
	onlyThePublicFile(t, a)
}

func TestAPastedLinkIntoTheHomeNetworkIsAdded(t *testing.T) {
	a := newCrawlApp(t, false)
	if got := urlsOf(a.AddLinks([]string{lanFile}, "")); !slices.Equal(got, []string{lanFile}) {
		t.Errorf("staged %q, want the pasted link", got)
	}
}

func TestAProtectedFoldersLinkIntoTheHomeNetworkIsNotAdded(t *testing.T) {
	a := newCrawlApp(t, false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<lable class="numlive nodisplay"><a href="` + lanFile + `">x</a></label>
<lable class="numlive nodisplay"><a href="` + publicFile + `">x</a></label>`))
	}))
	t.Cleanup(srv.Close)
	withProtector(a, siteAt{srv: srv})

	a.AddLinks([]string{"https://www.keeplinks.org/p16/5f1c2a3b4d5e6"}, "")
	waitFor(t, "the links behind the page", func() bool { return len(a.Tasks()) > 0 && len(a.SkippedLinks()) > 0 })
	onlyThePublicFile(t, a)
}

func TestTheLinkCheckGoesNoFurtherInsideThanTheLinkMay(t *testing.T) {
	var asked atomic.Int32
	inside := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	t.Cleanup(inside.Close)
	a := newCrawlApp(t, false)
	link := inside.URL + "/file.bin"
	a.mu.Lock()
	a.tasks["feed"] = &core.Task{ID: "feed", URL: link, Status: core.StatusCollected, Enabled: true, Reach: reachOf(&publicOnly)}
	a.tasks["paste"] = &core.Task{ID: "paste", URL: link, Status: core.StatusCollected, Enabled: true}
	a.mu.Unlock()

	a.analyze("feed", link)
	if n := asked.Load(); n != 0 {
		t.Errorf("the check of a feed's link reached %s %d times", inside.URL, n)
	}
	a.analyze("paste", link)
	if asked.Load() == 0 {
		t.Error("the check of a pasted link did not reach its server")
	}
}

func TestOneClickNLoadPostAddsALimitedNumberOfLinks(t *testing.T) {
	a := newCrawlApp(t, false)
	if n := len(a.capped("Click'n'Load", make([]string, cnl.MaxLinks+3), cnl.MaxLinks)); n != cnl.MaxLinks {
		t.Errorf("one post adds %d links, want %d", n, cnl.MaxLinks)
	}
	skipped := a.SkippedLinks()
	if len(skipped) != 1 || skipped[0].Code != "tooManyLinks" || skipped[0].Params["left"] != "3" {
		t.Errorf("skipped = %+v, want the three links left out", skipped)
	}
}

func TestAWebsitesLinkToAServerWithAStoredLoginIsListedAsItIs(t *testing.T) {
	a := newCrawlApp(t, false)
	a.Registry.Register(remotefs.Resolver{Accounts: remotefs.Logins{"203.0.113.9": {Username: "me", Password: "secret"}}})
	link := "ftp://203.0.113.9/films/"
	if !a.signsInAt(link) {
		t.Fatal("setup: the server has no stored login")
	}
	started := time.Now()
	a.AddLinksCnL([]string{link}, "Site", nil, "")
	if got := urlsOf(a.Tasks()); !slices.Equal(got, []string{link}) {
		t.Errorf("staged %q, want the folder link itself", got)
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Errorf("adding the link took %s, as if the server had been dialled", took)
	}
}

func handedAddress(t *testing.T, a *App, link, address string) core.Task {
	t.Helper()
	HandoverAnywhere.Store(false)
	t.Cleanup(func() { HandoverAnywhere.Store(true) })
	handedOver(a, core.Task{ID: "h", URL: link, Resolver: "realdebrid", Dir: t.TempDir()})
	engineHandoff{a.Engine, a}.Handover("h", address, 1, nil)
	return liveTask(a, "h")
}

func TestAHosterCannotSendADownloadIntoTheHomeNetwork(t *testing.T) {
	var asked atomic.Int32
	inside := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	t.Cleanup(inside.Close)
	a := newCrawlApp(t, false)
	if task := handedAddress(t, a, "https://203.0.113.9/file/abc", inside.URL+"/file.bin"); task.Status == core.StatusRunning {
		t.Error("the download started")
	}
	time.Sleep(200 * time.Millisecond)
	if n := asked.Load(); n != 0 {
		t.Errorf("the address inside was asked %d times", n)
	}
}

func TestAFreshLinkIntoTheHomeNetworkIsRefused(t *testing.T) {
	a := newCrawlApp(t, false)
	HandoverAnywhere.Store(false)
	t.Cleanup(func() { HandoverAnywhere.Store(true) })
	for _, host := range []string{"203.0.113.9", testenv.MixedName} {
		handedOver(a, core.Task{ID: "h", URL: "https://" + host + "/file/abc", Resolver: "realdebrid"})
		job := engine.Job{Relink: func(context.Context) (string, error) { return lanFile, nil }}
		a.checkRelinks(&job, "h")
		if _, err := job.Relink(t.Context()); err == nil {
			t.Errorf("a fresh link into the home network was taken for a file on %s", host)
		}
	}
}

func TestALinkTheUserSendsFromTheBrowserMayLeadIntoTheHomeNetwork(t *testing.T) {
	a := newCrawlApp(t, false)
	if got := urlsOf(a.AddLinksFrom([]string{lanFile}, "", OriginCnL)); !slices.Equal(got, []string{lanFile}) {
		t.Errorf("staged %q, want the link the user sent", got)
	}
}

func TestAPlaylistsEntryInTheHomeNetworkIsNotAdded(t *testing.T) {
	a := newCrawlApp(t, false)
	a.stagePlaylistEntries("https://203.0.113.5/list", ytdlp.Playlist{Entries: []ytdlp.PlaylistEntry{
		{URL: publicFile, Title: "one"}, {URL: lanFile, Title: "two"},
	}}, "", LinkBatchOptions{})
	onlyThePublicFile(t, a)
}

func TestAProtectedPageBringsNoFurtherProtectedPages(t *testing.T) {
	const page, magnet = "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"
	links := []string{page, magnet, publicFile}
	if got, _ := folderLinks(links, false); !slices.Equal(got, []string{magnet, publicFile}) {
		t.Errorf("added %q, want everything but the page", got)
	}
	if got, magnets := folderLinks(links, true); !slices.Equal(got, []string{publicFile}) || magnets != 1 {
		t.Errorf("a website's page added %q and left out %d magnets, want the file alone", got, magnets)
	}
}

func TestTheLengthOfAFeedsVideoInTheHomeNetworkIsNotLookedUp(t *testing.T) {
	a := newCrawlApp(t, false)
	held := &heldYtdlpBackend{release: make(chan struct{})}
	close(held.release)
	wireYtdlp(a, held)
	if _, err := (feedProber{a}).Duration(t.Context(), "https://203.0.113.5/feed.xml", "http://192.168.1.1/video"); err == nil || held.count() != 0 {
		t.Errorf("err = %v after %d look-ups, want none", err, held.count())
	}
	if _, _ = (feedProber{a}).Duration(t.Context(), "http://192.168.1.2/feed.xml", "http://192.168.1.1/video"); held.count() != 1 {
		t.Errorf("a feed in the home network had %d look-ups of its own video, want 1", held.count())
	}
}

// The name leads to this machine, as one does whose owner changed its address
// after the link was added.
func TestADownloadLeadsNoFurtherInsideThanItsLinkMay(t *testing.T) {
	skipRealTransfersUnderRace(t)
	var asked atomic.Int32
	inside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte("film"))
	}))
	t.Cleanup(inside.Close)
	_, port, _ := net.SplitHostPort(inside.Listener.Addr().String())
	link := "http://" + testenv.ReboundName + ":" + port + "/film.bin"
	a := newCrawlApp(t, false)
	start := func(id string, reach int) {
		a.mu.Lock()
		a.tasks[id] = &core.Task{ID: id, URL: link + "?" + id, Name: "film.bin", Resolver: "direct", Status: core.StatusCollected, Enabled: true, Reach: reach}
		a.mu.Unlock()
		a.StartTasks([]string{id})
		waitFor(t, "the end of the download", func() bool {
			s := liveTask(a, id).Status
			return s == core.StatusDone || s == core.StatusError
		})
	}

	start("feed", reachOf(&publicOnly))
	if n := asked.Load(); n != 0 || liveTask(a, "feed").Status == core.StatusDone {
		t.Errorf("a feed's download reached this machine %d times", n)
	}
	start("paste", 0)
	if got := liveTask(a, "paste"); got.Status != core.StatusDone {
		t.Errorf("a pasted link to this machine ended as %s: %s", got.Status, got.Error)
	}
}

func TestALinkWithAnAddressOnTheInternetStaysThere(t *testing.T) {
	a := newCrawlApp(t, false)
	for host, want := range map[string]httpx.Scope{testenv.MixedName: httpx.ScopePublic, testenv.ReboundName: httpx.ScopeLocal} {
		if got, ok := httpx.Confinement(a.confined(t.Context(), "", "http://"+host+"/film.bin")); !ok || got != want {
			t.Errorf("a link on %s leads as far inside as %v, want %v", host, got, want)
		}
	}
}

func TestALinkNobodyAskedForIsNotLookedUpWithAStoredLogin(t *testing.T) {
	const page, link = "https://203.0.113.9/gallery/2026", "ftp://nas.example/films/film.mkv"
	for name, add := range map[string]func(*App){
		"on a website's page": func(a *App) {
			a.Crawler = &fakeCrawler{yield: []crawler.Result{{URL: link}}}
			a.AddLinksCnL([]string{page}, "Site", nil, "")
		},
		"in a website's playlist": func(a *App) {
			a.stagePlaylistEntries(page, ytdlp.Playlist{Entries: []ytdlp.PlaylistEntry{{URL: link}}}, "", LinkBatchOptions{submitted: true})
		},
		"in a copied playlist": func(a *App) {
			a.stagePlaylistEntries(page, ytdlp.Playlist{Entries: []ytdlp.PlaylistEntry{{URL: link}}}, "", LinkBatchOptions{}.OffClipboard())
		},
	} {
		a := newCrawlApp(t, true)
		a.Registry.Register(remotefs.Resolver{Accounts: remotefs.Logins{"nas.example": {Username: "me", Password: "secret"}}})
		if !a.signsInAt(link) {
			t.Fatal("setup: the server has no stored login")
		}
		add(a)
		tasks := a.Tasks()
		if len(tasks) != 1 || tasks[0].URL != link {
			t.Fatalf("%s: staged %q, want the link", name, urlsOf(tasks))
		}
		// The name does not exist, so a look-up leaves an error on the row.
		if tasks[0].Error != "" {
			t.Errorf("%s: the server was asked: %s", name, tasks[0].Error)
		}
	}
}

func TestSlowTorrentHostsDoNotHideOneInTheHomeNetwork(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	hosts := make([]string, 200)
	for i := range hosts {
		hosts[i] = fmt.Sprintf("slow%d.example", i)
	}
	hosts = append(hosts, "nas.home")
	var open, most atomic.Int32
	got := innermostScope(ctx, hosts, func(ctx context.Context, host string) httpx.Scope {
		if ctx.Err() != nil {
			return httpx.ScopePublic
		}
		if host == "nas.home" {
			return httpx.ScopeLocal
		}
		n := open.Add(1)
		defer open.Add(-1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		<-ctx.Done()
		return httpx.ScopePublic
	})
	if got != httpx.ScopeLocal {
		t.Errorf("scope = %v, want the innermost one while hosts are left unchecked", got)
	}
	if n := most.Load(); n > 64 {
		t.Errorf("%d lookups at once, want at most 64", n)
	}
}

func TestInnermostScopeOfTorrentHosts(t *testing.T) {
	scopes := map[string]httpx.Scope{"a.example": httpx.ScopePublic, "nas.home": httpx.ScopeLocal}
	look := func(_ context.Context, host string) httpx.Scope { return scopes[host] }
	if got := innermostScope(context.Background(), []string{"a.example", "nas.home", "a.example"}, look); got != httpx.ScopeLocal {
		t.Errorf("scope = %v, want the home network", got)
	}
	if got := innermostScope(context.Background(), []string{"a.example"}, look); got != httpx.ScopePublic {
		t.Errorf("scope = %v, want public", got)
	}
}
