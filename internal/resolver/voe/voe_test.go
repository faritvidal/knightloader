package voe

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*.html
var testdata embed.FS

const stream = "https://usercontent-media-cdn-w6d2nzfqusxohvckjyvx.latencywriter-uplink.com/engine/hls2/01/18464/k3m9x2p7q1ab_,n,.urlset/master.m3u8?t=e1Is9GzPfMuXW0FaiYIJg5SYrclBRfgoV5pd3PkEue4&s=1797378670&e=14400&f=92323651&node=bG7VtcjQHpXJ1w3mq8Ue0p1e2HHqNfVRQvAU/lWenUE=&i=10.0&sp=2500&asn=0&q=n&rq=af8FI8ogluS4pjOjdU0GKu7V31Xhp3pziNSVvssq"

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://voe.sx/e/k3m9x2p7q1ab":      "https://voe.sx/k3m9x2p7q1ab",
		"https://voe.sx/K3M9X2P7Q1AB":        "https://voe.sx/k3m9x2p7q1ab",
		"https://www.voe.sx/k3m9x2p7q1ab":    "https://voe.sx/k3m9x2p7q1ab",
		"https://voe.sx/register":            "",
		"https://other.example/k3m9x2p7q1ab": "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestTheEncodedPlayerSettingsGiveTheStream(t *testing.T) {
	pages, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	xfstest.CheckMedia(t, xfstest.Media{
		Site:   Site,
		Pages:  pages,
		Routes: map[string]string{"/e/k3m9x2p7q1ab": "player.html", "/e/g0n3g0n3g0n3": "gone.html"},
		Link:   "https://voe.sx/k3m9x2p7q1ab",
		Gone:   "https://voe.sx/e/g0n3g0n3g0n3",
		Name:   "Fantastic Mr Fox 2009.mp4",
		URL:    stream,
		HLS:    true,
	})
}

func TestThePlayerIsReadOnTheMirrorThePageSendsTheBrowserTo(t *testing.T) {
	read := func(name string) string {
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	player := read("player.html")
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/e/k3m9x2p7q1ab" {
			_, _ = w.Write([]byte(player))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(mirror.Close)
	redirect := strings.ReplaceAll(read("embed.html"), "https://mirror.example.org", mirror.URL)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(redirect))
	}))
	t.Cleanup(srv.Close)
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	p, err := c.Open(context.Background(), c.NewSession(), "https://voe.sx/e/k3m9x2p7q1ab")
	if err != nil {
		t.Fatal(err)
	}
	if p.Direct != stream || p.Stream.Referer != mirror.URL+"/e/k3m9x2p7q1ab" {
		t.Errorf("read %q from %q, want the stream of the mirror's player", p.Direct, p.Stream.Referer)
	}
}
