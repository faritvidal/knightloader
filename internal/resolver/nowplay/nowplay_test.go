package nowplay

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
		"https://nowplay.to/embk3m9x2p7q1ab":   "https://nowplay.to/k3m9x2p7q1ab",
		"https://nowplay.to/k3m9x2p7q1ab":      "https://nowplay.to/k3m9x2p7q1ab",
		"https://nowplay.to/?op=registration":  "",
		"https://nowplay.to/k3m9x2p7q1ab.html": "https://nowplay.to/k3m9x2p7q1ab",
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
		Link:   "https://nowplay.to/embk3m9x2p7q1ab",
		Gone:   "https://nowplay.to/g0n3g0n3g0n3",
		Name:   "fantastic-mr-fox-2009 2160p.mp4",
		URL:    "https://belisee.nowplay.to/hls2/01/00000/k3m9x2p7q1ab_n/master.m3u8?t=wu98bFQGoDoq2TkkjNq4X0gO3ONtdWy-Wb_tcIhy9Us&s=1797378463&e=43200&v=10988543&i=0.0&sp=0",
		HLS:    true,
	})
}
