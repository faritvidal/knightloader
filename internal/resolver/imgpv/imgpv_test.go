package imgpv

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
		"https://imgpv.com/k3m9x2p7q1ab":                                         "https://imgpv.com/k3m9x2p7q1ab",
		"https://imgpv.com/k3m9x2p7q1ab/RedFoxInTheSnowAtLakeConstance.jpg.html": "https://imgpv.com/k3m9x2p7q1ab",
		"https://www.imgpv.com/K3M9X2P7Q1AB":                                     "https://imgpv.com/k3m9x2p7q1ab",
		"https://imgpv.com/users/someone":                                        "",
		"https://s1.imgpv.com/i/00044/k3m9x2p7q1ab.jpg":                          "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file name on the page is cut short, the title has it whole.
func TestTheFullPictureIsTakenUnderThePagesTitle(t *testing.T) {
	pages, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	xfstest.CheckMedia(t, xfstest.Media{
		Site:   Site,
		Pages:  pages,
		Routes: map[string]string{"/k3m9x2p7q1ab": "file.html", "/g0n3g0n3g0n3": "gone.html"},
		Link:   "https://imgpv.com/k3m9x2p7q1ab/RedFoxInTheSnowAtLakeConstance.jpg.html",
		Gone:   "https://imgpv.com/g0n3g0n3g0n3",
		Name:   "Red fox in the snow at Lake Constance.jpg",
		URL:    "https://s1.imgpv.com/i/00044/k3m9x2p7q1ab.jpg",
	})
}
