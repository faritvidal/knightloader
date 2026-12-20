package dailyuploads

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
		"https://dailyuploads.net/3xmdij5fqred":            "https://dailyuploads.net/3xmdij5fqred",
		"https://dailyuploads.net/3xmdij5fqred/a.rar.html": "https://dailyuploads.net/3xmdij5fqred",
		"http://www.dailyuploads.net/3XMDIJ5FQRED":         "https://dailyuploads.net/3xmdij5fqred",
		"https://dailyuploads.im/3xmdij5fqred":             "https://dailyuploads.net/3xmdij5fqred",
		"https://dailyuploads.io/3xmdij5fqred/a.rar":       "https://dailyuploads.net/3xmdij5fqred",
		"https://dailyuploads.vip/3xmdij5fqred":            "https://dailyuploads.net/3xmdij5fqred",
		"https://dailyuploads.cc/3xmdij5fqred":             "",
		"https://dailyuploads.in/3xmdij5fqred":             "",
		"https://dailyuploads.net/?op=registration":        "",
		"https://dailyuploads.net/3xmdij5fqre":             "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the size in a chip of its own.
func TestDailyUploadsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
