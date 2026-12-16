package mp4plus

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
		"https://mp4plus.org/k3m9x2p7q1ab":     "https://mp4plus.org/k3m9x2p7q1ab",
		"https://mp4plus.org/?op=registration": "",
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
		Link:   "https://mp4plus.org/k3m9x2p7q1ab",
		Gone:   "https://mp4plus.org/g0n3g0n3g0n3",
		Name:   "k3m9x2p7q1ab.mp4",
		URL:    "https://aflm-srv1-lkf.cdnz.quest/yh5caaw4p3ikjnl75yxkrkly5julirbzh3wq746undixeyilyrktfalr5iga/v.mp4",
	})
}
