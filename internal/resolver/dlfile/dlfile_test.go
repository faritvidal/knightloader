package dlfile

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
		"https://dl-file.com/1izyvsyxhp12":               "https://dl-file.com/1izyvsyxhp12",
		"http://www.dl-file.com/1IZYVSYXHP12/a.rar.html": "https://dl-file.com/1izyvsyxhp12",
		"https://dl-file.com/1izyvsyxhp12.html":          "https://dl-file.com/1izyvsyxhp12",
		"https://dl-file.com/?op=registration":           "",
		"https://dl-file.com/1izyvsyxhp1":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The second form is on the file page, so its countdown and captcha are the
// only ones.
func TestDLFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
