package mp4upload

import (
	"embed"
	"io/fs"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*.html
var testdata embed.FS

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.mp4upload.com/k3m9x2p7q1ab":                "https://mp4upload.com/k3m9x2p7q1ab",
		"https://mp4upload.com/embed-k3m9x2p7q1ab.html":         "https://mp4upload.com/k3m9x2p7q1ab",
		"https://www.mp4upload.com/K3M9X2P7Q1AB/Fox.mp4.html":   "https://mp4upload.com/k3m9x2p7q1ab",
		"https://www.mp4upload.com/?op=registration":            "",
		"https://a4.mp4upload.com:183/d/k3m9x2p7q1ab/video.mp4": "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestTheVideoIsTakenFromThePlayerPage(t *testing.T) {
	pages, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	xfstest.CheckMedia(t, xfstest.Media{
		Site:   Site,
		Pages:  pages,
		Routes: map[string]string{"/embed-k3m9x2p7q1ab.html": "embed.html", "/embed-g0n3g0n3g0n3.html": "gone.html"},
		Link:   "https://www.mp4upload.com/k3m9x2p7q1ab",
		Gone:   "https://www.mp4upload.com/g0n3g0n3g0n3",
		Name:   "Fantastic_Mr_Fox.mp4",
		URL:    "https://a4.mp4upload.com:183/d/xkxt2lfvz3b4quuol2sboyk2jkl5uz4uawioio4h54jlci32qakzcqnqb6ryu5bjsec57bgn/video.mp4",
	})
}
