package fastream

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
		"https://fastream.to/k3m9x2p7q1ab":            "https://fastream.to/k3m9x2p7q1ab",
		"https://fastream.to/?op=registration":        "",
		"https://fastream.to/embed-k3m9x2p7q1ab.html": "https://fastream.to/k3m9x2p7q1ab",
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
		Routes: map[string]string{"/k3m9x2p7q1ab": "file.html", "POST /k3m9x2p7q1ab": "player.html", "/g0n3g0n3g0n3": "gone.html"},
		Link:   "https://fastream.to/k3m9x2p7q1ab",
		Gone:   "https://fastream.to/g0n3g0n3g0n3",
		Name:   "Fantastic_Mr_Fox_2009.mp4",
		URL:    "https://s40.fastream.to/hls2/23/00029/xewatsw7jtds_l/master.m3u8?t=RypNuvXAkokR9wJmDanHz17tCeoTie3E6PeAgOQJ0W0&s=1797378461&e=43200&v=5041&i=0.3&sp=0",
		HLS:    true,
	})
}
