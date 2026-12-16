package vidoba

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
		"https://vidroba.com/k3m9x2p7q1ab":    "https://vidoba.org/k3m9x2p7q1ab",
		"https://vidoba.org/k3m9x2p7q1ab":     "https://vidoba.org/k3m9x2p7q1ab",
		"https://vidoba.org/?op=registration": "",
		"https://vidoba.net/k3m9x2p7q1ab":     "https://vidoba.org/k3m9x2p7q1ab",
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
		Routes: map[string]string{"/embed-k3m9x2p7q1ab.html": "embed.html", "/embed-g0n3g0n3g0n3.html": "gone.html"},
		Link:   "https://vidroba.com/k3m9x2p7q1ab",
		Gone:   "https://vidoba.org/g0n3g0n3g0n3",
		Name:   "k3m9x2p7q1ab.mp4",
		URL:    "https://vroba-store3-cxs.cdnz.quest/hls2/02/00107/k3m9x2p7q1ab_,l,n,.urlset/master.m3u8?t=Pgau1ech_Opj3rK0qJLTJgAyPjvLkCxiVAqPJEye9nE&s=1797378491&e=43200&v=4538&i=0.3&sp=0",
		HLS:    true,
	})
}
