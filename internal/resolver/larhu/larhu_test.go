package larhu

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
		"https://larhu.com/k3m9x2p7q1ab":         "https://larhu.website/k3m9x2p7q1ab",
		"https://larhu.website/k3m9x2p7q1ab":     "https://larhu.website/k3m9x2p7q1ab",
		"https://larhu.website/?op=registration": "",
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
		Link:   "https://larhu.com/k3m9x2p7q1ab",
		Gone:   "https://larhu.website/g0n3g0n3g0n3",
		Name:   "FantasticMrFox.mp4",
		URL:    "https://fav.larhu.website/hls/vxzxht5nqoqfycihmtk7zxhdcsdouqsud6hgexcmdh6pddm6xfpi3hzuweqq/index-v1-a1.m3u8",
		HLS:    true,
	})
}
