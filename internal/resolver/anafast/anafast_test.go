package anafast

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
		"https://anafast.org/k3m9x2p7q1ab":     "https://anafast.org/k3m9x2p7q1ab",
		"https://anafast.org/?op=registration": "",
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
		Link:   "https://anafast.org/k3m9x2p7q1ab",
		Gone:   "https://anafast.org/g0n3g0n3g0n3",
		Name:   "k3m9x2p7q1ab.mp4",
		URL:    "https://afast-tmp2-lcd.cdnz.quest/hls2/01/00076/k3m9x2p7q1ab_,l,n,.urlset/master.m3u8?t=7SENu-cejLc8HmaaPL0DFgSHOsBajjxEqPwMP-EzKLo&s=1797378444&e=18000&v=222147203&i=0.3&sp=0",
		HLS:    true,
	})
}
