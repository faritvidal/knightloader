package vidspeed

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
		"https://vidspeeds.org/k3m9x2p7q1ab.html": "https://vidspeed.space/k3m9x2p7q1ab",
		"https://vidspeed.space/k3m9x2p7q1ab":     "https://vidspeed.space/k3m9x2p7q1ab",
		"https://vidspeed.space/?op=registration": "",
		"https://vidspeed.org/k3m9x2p7q1ab":       "https://vidspeed.space/k3m9x2p7q1ab",
		"https://vidspeeds.com/k3m9x2p7q1ab":      "https://vidspeed.space/k3m9x2p7q1ab",
		"https://vidspeed.net/k3m9x2p7q1ab":       "https://vidspeed.space/k3m9x2p7q1ab",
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
		Link:   "https://vidspeeds.org/k3m9x2p7q1ab.html",
		Gone:   "https://vidspeed.space/g0n3g0n3g0n3",
		Name:   "FantasticMrFox.mp4",
		URL:    "https://vsped-eco3-zdt.cdnz.quest/hls2/01/00120/k3m9x2p7q1ab_,l,n,.urlset/master.m3u8?t=H1YWhEjMkh9hqiMbtHGak81ADJXhPqAOesMrIlLTUuc&s=1797378504&e=43200&v=9756&i=0.3&sp=0",
		HLS:    true,
	})
}
