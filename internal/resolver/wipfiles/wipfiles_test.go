package wipfiles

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
		"https://wipfiles.net/7dqgpdytnofq":               "https://wipfiles.net/7dqgpdytnofq",
		"http://www.wipfiles.net/7DQGPDYTNOFQ/a.rar.html": "https://wipfiles.net/7dqgpdytnofq",
		"https://wipfiles.net/7dqgpdytnofq.html":          "https://wipfiles.net/7dqgpdytnofq",
		"https://wipfiles.net/?op=registration":           "",
		"https://wipfiles.net/7dqgpdytnof":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestWipFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
