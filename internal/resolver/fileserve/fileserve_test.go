package fileserve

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
		"https://fileserve.com/7s68tq9oujhj":                "https://fileserve.com/7s68tq9oujhj",
		"https://fileserve.com/7s68tq9oujhj/yuzu.part3.rar": "https://fileserve.com/7s68tq9oujhj",
		"http://www.fileserve.com/7S68TQ9OUJHJ.html":        "https://fileserve.com/7s68tq9oujhj",
		"https://fileserve.com/login/":                      "",
		"https://fileserve.com/7s68tq9oujh":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the size before the upload date, and a deleted
// file's page answers 404.
func TestFileServesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
