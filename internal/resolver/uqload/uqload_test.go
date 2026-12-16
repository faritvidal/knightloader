package uqload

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
		"https://uqload.to/embed-k3m9x2p7q1ab.html": "https://uqload.vc/k3m9x2p7q1ab",
		"https://uqload.vc/k3m9x2p7q1ab":            "https://uqload.vc/k3m9x2p7q1ab",
		"https://uqload.vc/?op=registration":        "",
		"https://uqload.is/k3m9x2p7q1ab":            "https://uqload.vc/k3m9x2p7q1ab",
		"https://uqload.bz/k3m9x2p7q1ab":            "https://uqload.vc/k3m9x2p7q1ab",
		"https://uqload.com/k3m9x2p7q1ab.html":      "https://uqload.vc/k3m9x2p7q1ab",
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
		Link:   "https://uqload.to/embed-k3m9x2p7q1ab.html",
		Gone:   "https://uqload.vc/g0n3g0n3g0n3",
		Name:   "Fantastic Mr Fox 2009.mp4",
		URL:    "https://strm9.uqload.vc/hls2/01/06520/k3m9x2p7q1ab_h/master.m3u8?t=a_5FHdd6iw8oSpIPfSbQSphLjRPgMQibpU69O1Nd42k&s=1797378438&e=14400&v=6390&i=0.0&sp=0",
		HLS:    true,
	})
}
