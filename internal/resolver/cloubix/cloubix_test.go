package cloubix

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
		"https://cloubix.com/72j1rer3tv8f":               "https://cloubix.com/72j1rer3tv8f",
		"http://www.cloubix.com/72J1RER3TV8F/a.rar.html": "https://cloubix.com/72j1rer3tv8f",
		"https://cloubix.com/72j1rer3tv8f.html":          "https://cloubix.com/72j1rer3tv8f",
		"https://cloubix.com/?op=registration":           "",
		"https://cloubix.com/72j1rer3tv8":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestCloubixsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
