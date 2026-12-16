package savefiles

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
		"https://savefiles.com/e/k3m9x2p7q1ab":   "https://savefiles.com/k3m9x2p7q1ab",
		"https://savefiles.com/k3m9x2p7q1ab":     "https://savefiles.com/k3m9x2p7q1ab",
		"https://savefiles.com/?op=registration": "",
		"https://savefiles.com/d/k3m9x2p7q1ab":   "https://savefiles.com/k3m9x2p7q1ab",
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
		Link:   "https://savefiles.com/e/k3m9x2p7q1ab",
		Gone:   "https://savefiles.com/g0n3g0n3g0n3",
		Name:   "k3m9x2p7q1ab.mp4",
		URL:    "https://s1.savefiles.com/hls2/01/00187/,k3m9x2p7q1ab_n,.urlset/master.m3u8?t=ERDHGLDPlU1UAmWNukw6wIFTKWK0W_ID15kHa3TzkpI&s=1797380264&e=43200&v=921922&i=0.0&sp=0",
		HLS:    true,
	})
}
