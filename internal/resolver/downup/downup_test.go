package downup

import (
	"embed"
	"io/fs"
	"net/http"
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
		"https://downup.me/lreqtk7aat44":                   "https://downup.me/lreqtk7aat44",
		"https://downup.me/lreqtk7aat44.html":              "https://downup.me/lreqtk7aat44",
		"http://www.downup.me/LREQTK7AAT44/Fox_Badger.pdf": "https://downup.me/lreqtk7aat44",
		"https://downup.space/lreqtk7aat44":                "https://downup.me/lreqtk7aat44",
		"https://dwp.la/lreqtk7aat44":                      "https://downup.me/lreqtk7aat44",
		"https://downup.me/login/":                         "",
		"https://downup.me/lreqtk7aat4":                    "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page sizes the file in brackets after the link it repeats, and
// holds the free and the premium button in forms of their own.
func TestDownUpsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
