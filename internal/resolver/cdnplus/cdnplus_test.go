package cdnplus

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
		"https://cdnplus.org/embed-k3m9x2p7q1ab.html": "https://cdnplus.org/k3m9x2p7q1ab",
		"https://cdnplus.org/k3m9x2p7q1ab":            "https://cdnplus.org/k3m9x2p7q1ab",
		"https://cdnplus.org/?op=registration":        "",
		"https://cdnplus.buzz/k3m9x2p7q1ab":           "https://cdnplus.org/k3m9x2p7q1ab",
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
		Link:   "https://cdnplus.org/embed-k3m9x2p7q1ab.html",
		Gone:   "https://cdnplus.org/g0n3g0n3g0n3",
		Name:   "k3m9x2p7q1ab.mp4",
		URL:    "https://store3-lmv.brqz.online/hls2/02/00006/k3m9x2p7q1ab_,l,n,h,x,.urlset/master.m3u8?t=h3lHGKnMaXly0NVLKQUvYPhIU8XvZGhTUBISr3NUbog&s=1797378448&e=43200&v=415983555&i=0.0&sp=0",
		HLS:    true,
	})
}
