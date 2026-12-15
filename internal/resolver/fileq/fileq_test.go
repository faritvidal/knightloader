package fileq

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
		"https://fileq.net/7fl7kxoerf67":              "https://fileq.net/7fl7kxoerf67",
		"https://fileq.net/7fl7kxoerf67.html":         "https://fileq.net/7fl7kxoerf67",
		"http://www.fileq.net/7FL7KXOERF67/Fox.zip":   "https://fileq.net/7fl7kxoerf67",
		"https://fileq.net/report_file?id=o4gdaug6dg": "",
		"https://fileq.net/?op=registration":          "",
		"https://fileq.net/7fl7kxoerf6":               "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the free form with its countdown and Turnstile check
// straight away, and names and sizes the file in a card of its own.
func TestFileQsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
