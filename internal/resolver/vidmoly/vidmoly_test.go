package vidmoly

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
		"https://vidmoly.net/k3m9x2p7q1ab":           "https://vidmoly.net/k3m9x2p7q1ab",
		"https://vidmoly.net/?op=registration":       "",
		"https://vidmoly.me/k3m9x2p7q1ab":            "https://vidmoly.net/k3m9x2p7q1ab",
		"https://vidmoly.me/embed-k3m9x2p7q1ab.html": "https://vidmoly.net/k3m9x2p7q1ab",
		"https://vidmoly.biz/k3m9x2p7q1ab":           "https://vidmoly.net/k3m9x2p7q1ab",
		"https://vidmoly.me/w/k3m9x2p7q1ab":          "",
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
		Link:   "https://vidmoly.me/embed-k3m9x2p7q1ab.html",
		Gone:   "https://vidmoly.net/g0n3g0n3g0n3",
		Name:   "Fantastic Mr Fox.mp4",
		URL:    "https://box-1470-u.vmcld.space/hls2/02/01934/k3m9x2p7q1ab_n/master.m3u8?t=lmzp8_8Dv7PW38Au2tyd8gc0QgXMvdx30YBgNubbT8s=&s=1797378487&e=43200&v=&srv=box-1470-u&i=0.4&sp=0&asn=0",
		HLS:    true,
	})
}
