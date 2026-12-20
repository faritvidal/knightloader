package upbolt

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
		"https://upbolt.to/e/k3m9x2p7q1ab":   "https://upbolt.to/k3m9x2p7q1ab",
		"https://upbolt.to/k3m9x2p7q1ab":     "https://upbolt.to/k3m9x2p7q1ab",
		"https://upbolt.to/?op=registration": "",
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
		Routes: map[string]string{"/e/k3m9x2p7q1ab": "shell.html", "POST /dl": "player.html", "/e/g0n3g0n3g0n3": "shell.html"},
		Link:   "https://upbolt.to/e/k3m9x2p7q1ab",
		Gone:   "https://upbolt.to/g0n3g0n3g0n3",
		Name:   "Fantastic_Mr_Fox_2009-720p.mp4",
		URL:    "https://s017.upbolt.to/hls2/01/00046/,k3m9x2p7q1ab_l,k3m9x2p7q1ab_n,k3m9x2p7q1ab_h,.urlset/master.m3u8?t=B4dMzhTD36NSsT-HqwsRWkjg4EfoPphj_CaIBd-ZGt8&s=1797380269&e=86400&v=53486477&i=0.3&sp=1000",
		HLS:    true,
	})
}
