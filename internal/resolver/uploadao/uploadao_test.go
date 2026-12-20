package uploadao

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
		"https://uploadao.com/gp17yu47pf0p":                       "https://uploadao.com/gp17yu47pf0p",
		"https://uploadao.com/gp17yu47pf0p.html":                  "https://uploadao.com/gp17yu47pf0p",
		"http://www.uploadao.com/GP17YU47PF0P/tcl30-Gc22V37h.mp4": "https://uploadao.com/gp17yu47pf0p",
		"https://uploadao.com/premium":                            "",
		"https://uploadao.com/gp17yu47pf0":                        "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page names and sizes the file in a banner of its own and holds
// the free button only, beside an advert that looks like a download.
func TestUploadaosOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
