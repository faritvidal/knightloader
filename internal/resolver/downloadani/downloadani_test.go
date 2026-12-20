package downloadani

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
		"https://downloadani.me/us7q0z3x7mf2":                    "https://downloadani.me/us7q0z3x7mf2",
		"https://downloadani.me/us7q0z3x7mf2.html":               "https://downloadani.me/us7q0z3x7mf2",
		"http://www.downloadani.me/US7Q0Z3X7MF2/Planetarian.rar": "https://downloadani.me/us7q0z3x7mf2",
		"https://downloadani.me/download":                        "",
		"https://downloadani.me/us7q0z3x7mf":                     "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page is the script's own, and the second form counts down and
// asks for an hCaptcha.
func TestDownloadAnisOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
