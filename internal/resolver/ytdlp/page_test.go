package ytdlp

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

// A video page of a site yt-dlp has no extractor for, whose player gets its
// sources from a script on the page.
const (
	clipPage  = "http://clips.example/"
	clipLink  = clipPage + "de/mjBpve/harbour-at-dawn.html"
	clipFile  = "https://c23.cdn.example/xd/2cVgm6QXClCn/GvKN6BRSz4sLZj3w"
	clipTitle = "Harbour at dawn"
)

const clipSources = `<title>Harbour at dawn | Clips</title><script>
var sources = [];
sources.push({type:'video/mp4',src:'` + clipFile + `',engine:'html5'});
sources.push({type:'video/mp4',src:'https://d01.cdn.example/xd/2cVgm6QXClCn/GvKN6BRSz4sLZj3w',engine:'html5'});
</script>`

func clipSite(t *testing.T, body string) *http.Client {
	t.Helper()
	resolveNoHosts(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }))
	t.Cleanup(srv.Close)
	addr := srv.Listener.Addr().String()
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}}
}

func clipBackend(t *testing.T, body string) *Backend {
	t.Helper()
	b := fakeYtdlpBackend(t, "unknownpage")
	b.Client = clipSite(t, body)
	return b
}

func TestThePlayersSourcesOnAPage(t *testing.T) {
	for name, tc := range map[string]struct{ page, want, title string }{
		"a list built in a script": {clipSources, clipFile, clipTitle},
		"JSON with escaped slashes": {
			`<script>setup({"sources":[{"file":"https:\/\/cdn.example\/a","type":"video\/mp4"}]})</script>`,
			"https://cdn.example/a", "harbour-at-dawn",
		},
		"the best of several qualities": {
			`<script>s=[{src:"/a/480",type:"video/mp4",label:"480p"},{src:"/a/1080",type:"video/mp4",label:"1080p"},{src:"/a/720",type:"video/mp4",label:"720p"}]</script>`,
			clipPage + "a/1080", "harbour-at-dawn",
		},
		"a playlist": {
			`<script>s={src:"//cdn.example/master",type:"application/x-mpegURL"}</script>`,
			"http://cdn.example/master", "harbour-at-dawn",
		},
		"the name the page gives the video": {
			`<title>Watch free | Clips</title><script type="application/ld+json">{"@type":"VideoObject","name":"Harbour \"at\" dawn","url":"x"}</script>` + clipSources,
			clipFile, `Harbour "at" dawn`,
		},
	} {
		b := &Backend{Client: clipSite(t, tc.page)}
		s, ok := b.pageVideo(t.Context(), clipLink)
		if !ok || s.url != tc.want || s.title != tc.title {
			t.Errorf("%s: pageVideo = %+v, %v; want %q called %q", name, s, ok, tc.want, tc.title)
		}
	}
}

func TestAPageWithoutAPlayerHasNoVideo(t *testing.T) {
	for name, page := range map[string]string{
		"no script":            `<title>Clips</title><img src="a.jpg">`,
		"a script's own type":  `<script>load({type:"text/javascript",src:"https://ads.example/a.js"})</script>`,
		"a type without a src": `<script>canPlay({type:"video/mp4"})</script>`,
		"a stream at home":     `<script>s={type:"video/mp4",src:"http://192.168.1.1/reboot"}</script>`,
		"no web address":       `<script>s={type:"video/mp4",src:"blob:https://clips.example/1"}</script>`,
	} {
		b := &Backend{Client: clipSite(t, page)}
		if s, ok := b.pageVideo(t.Context(), clipLink); ok {
			t.Errorf("%s: pageVideo = %+v, want nothing", name, s)
		}
	}
}

func TestADownloadTakesTheVideoOfAPageYtdlpDoesNotKnow(t *testing.T) {
	b := clipBackend(t, clipSources)
	rec := &recorder{}
	b.onUpdate = rec.add
	b.run("task-1", clipLink)
	if got := rec.last(); got.Status != core.StatusDone {
		t.Fatalf("last update = %+v, want the download done", got)
	}
	argv, err := os.ReadFile(filepath.Join(b.dir, "clip.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--add-header\nReferer:" + clipLink, "title\n.+\n" + clipTitle, "--\n" + clipFile} {
		if !strings.Contains(string(argv), want) {
			t.Errorf("yt-dlp ran with %q, want %q among it", argv, want)
		}
	}
}

func TestAPageNobodyKnowsStaysUnsupported(t *testing.T) {
	b := clipBackend(t, "<title>Clips</title>")
	rec := &recorder{}
	b.onUpdate = rec.add
	b.run("task-1", clipLink)
	if got := rec.last(); got.Status != core.StatusError || !got.Unsupported {
		t.Errorf("last update = %+v, want the link passed on to the next backend", got)
	}
}

func TestTheProbeNamesTheVideoOfAPageYtdlpDoesNotKnow(t *testing.T) {
	res, err := clipBackend(t, clipSources).ProbeTitle(t.Context(), clipLink, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Title != clipTitle || len(res.Formats) != 1 || res.Formats[0].FormatID != clipFile {
		t.Errorf("probe = %+v, want %q at %q", res, clipTitle, clipFile)
	}
	if res.Extractor != "" || res.ID != "" {
		t.Errorf("identity = %q %q, want none from a word in the address", res.Extractor, res.ID)
	}
	if res.PlainFile {
		t.Error("the page itself was called a plain file, which would save its HTML")
	}
}

func TestTheListingCallsAPageWithAPlayerAVideo(t *testing.T) {
	pl, err := clipBackend(t, clipSources).ProbePlaylist(t.Context(), clipLink)
	if err != nil || !pl.Video {
		t.Errorf("ProbePlaylist = %+v, %v; want one video", pl, err)
	}
	if _, err := clipBackend(t, "<title>Clips</title>").ProbePlaylist(t.Context(), clipLink); err == nil {
		t.Error("a page without a player listed something")
	}
}
