package terabytez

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
		"https://terabytez.org/bfh61dt8dc8o":                "https://terabytez.org/bfh61dt8dc8o",
		"https://terabytez.org/bfh61dt8dc8o/a.zip.html":     "https://terabytez.org/bfh61dt8dc8o",
		"http://www.terabytez.org/BFH61DT8DC8O":             "https://terabytez.org/bfh61dt8dc8o",
		"https://terabytez.org/login?redirect=bfh61dt8dc8o": "",
		"https://terabytez.org/bfh61dt8dc8":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page names the file in a heading of its own.
func TestTeraBytezOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
