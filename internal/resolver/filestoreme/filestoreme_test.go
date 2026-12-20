package filestoreme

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
		"https://filestore.me/e0gs1sf2gg6e":           "https://filestore.me/e0gs1sf2gg6e",
		"https://filestore.me/e0gs1sf2gg6e/Paper.pdf": "https://filestore.me/e0gs1sf2gg6e",
		"http://www.filestore.me/E0GS1SF2GG6E.html":   "https://filestore.me/e0gs1sf2gg6e",
		"https://filestore.to/?d=E0GS1SF2GG":          "",
		"https://filestore.me/?op=registration":       "",
		"https://filestore.me/e0gs1sf2gg6":            "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The size only shows in a part of the page the site commented out.
func TestFileStoreMePagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
