package dupload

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
		"https://dupload.net/989xbgoh2m6v":                             "https://dupload.net/989xbgoh2m6v",
		"https://dupload.net/989xbgoh2m6v/COLLECTION_NO_9045.zip.html": "https://dupload.net/989xbgoh2m6v",
		"http://www.dupload.net/989XBGOH2M6V":                          "https://dupload.net/989xbgoh2m6v",
		"https://dupload.com/989xbgoh2m6v":                             "",
		"https://dupload.net/?op=registration":                         "",
		"https://dupload.net/989xbgoh2m6":                              "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the second form straight away, and the page of a
// deleted file names it File Not Found where the name would be.
func TestDUploadsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
