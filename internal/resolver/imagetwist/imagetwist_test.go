package imagetwist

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
		"https://imagetwist.com/k3m9x2p7q1ab/test.png":     "https://imagetwist.com/k3m9x2p7q1ab",
		"https://imagetwist.com/k3m9x2p7q1ab":              "https://imagetwist.com/k3m9x2p7q1ab",
		"https://imagetwist.com/?op=registration":          "",
		"https://croea.com/k3m9x2p7q1ab":                   "https://imagetwist.com/k3m9x2p7q1ab",
		"https://imageshimage.com/k3m9x2p7q1ab":            "https://imagetwist.com/k3m9x2p7q1ab",
		"https://phun.imagetwist.com/k3m9x2p7q1ab":         "https://imagetwist.com/k3m9x2p7q1ab",
		"https://imagetwist.com/th/32806/k3m9x2p7q1ab.png": "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestThePictureIsReadFromItsPage(t *testing.T) {
	pages, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	xfstest.CheckMedia(t, xfstest.Media{
		Site:   Site,
		Pages:  pages,
		Routes: map[string]string{"/k3m9x2p7q1ab": "file.html", "/g0n3g0n3g0n3": "gone.html"},
		Link:   "https://imagetwist.com/k3m9x2p7q1ab/test.png",
		Gone:   "https://imagetwist.com/g0n3g0n3g0n3",
		Name:   "test.png",
		URL:    "https://img32.imagetwist.com/i/32806/k3m9x2p7q1ab.png/test.png",
	})
}
