package vtube

import (
	"embed"
	"io/fs"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*.html
var testdata embed.FS

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://vtbe.to/k3m9x2p7q1ab.html":      "https://vtube.network/k3m9x2p7q1ab",
		"https://vtube.network/k3m9x2p7q1ab":     "https://vtube.network/k3m9x2p7q1ab",
		"https://vtube.network/?op=registration": "",
		"https://vtube.to/k3m9x2p7q1ab":          "https://vtube.network/k3m9x2p7q1ab",
		"https://vtplayer.net/k3m9x2p7q1ab":      "https://vtube.network/k3m9x2p7q1ab",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestTheVideoIsReadFromItsPage(t *testing.T) {
	pages, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	xfstest.CheckMedia(t, xfstest.Media{
		Site:   Site,
		Pages:  pages,
		Routes: map[string]string{"/k3m9x2p7q1ab": "file.html", "/g0n3g0n3g0n3": "gone.html"},
		Link:   "https://vtbe.to/k3m9x2p7q1ab.html",
		Gone:   "https://vtube.network/g0n3g0n3g0n3",
		Name:   "Fantastic Mr Fox 6.mp4",
		URL:    "https://str12.vtube.network/hls/,x5s4vbtan5yki6cgao64t67xm54eje7slp5sojhqkvbvs7p6v55yr7vrwsnq,.urlset/master.m3u8",
		HLS:    true,
	})
}
