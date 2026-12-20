package upload42

import (
	"embed"
	"io/fs"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*.html
var testdata embed.FS

func pages(t *testing.T) fs.FS {
	sub, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://upload42.com/w0xlwemj53wc":               "https://upload42.com/w0xlwemj53wc",
		"https://upload42.com/w0xlwemj53wc.html":          "https://upload42.com/w0xlwemj53wc",
		"http://www.upload42.com/W0XLWEMJ53WC/fox.mp4":    "https://upload42.com/w0xlwemj53wc",
		"https://u42.upload42.com/d/w0xlwemj53wc/fox.mp4": "",
		"https://upload42.com/?op=registration":           "",
		"https://upload42.com/w0xlwemj53w":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the free form with its countdown straight away and
// names the file in a heading of its own.
func TestUpload42sOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
