package vipr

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
		"https://vipr.im/k3m9x2p7q1ab.html":            "https://vipr.im/k3m9x2p7q1ab",
		"https://vipr.im/k3m9x2p7q1ab":                 "https://vipr.im/k3m9x2p7q1ab",
		"https://vipr.im/?op=registration":             "",
		"https://i7.vipr.im/th/00021/k3m9x2p7q1ab.jpg": "",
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
		Link:   "https://vipr.im/k3m9x2p7q1ab.html",
		Gone:   "https://vipr.im/g0n3g0n3g0n3",
		Name:   "fox_in_the_snow.jpg",
		URL:    "https://i7.vipr.im/i/00021/k3m9x2p7q1ab.jpg/fox_in_the_snow.jpg",
	})
}
