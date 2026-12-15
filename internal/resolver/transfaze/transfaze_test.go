package transfaze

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
		"https://transfaze.com/2y4nolfkqack":              "https://transfaze.com/2y4nolfkqack",
		"https://transfaze.com/2y4nolfkqack/Demo_1.3.zip": "https://transfaze.com/2y4nolfkqack",
		"http://www.transfaze.com/2Y4NOLFKQACK.html":      "https://transfaze.com/2y4nolfkqack",
		"https://transfaze.com/register/":                 "",
		"https://transfaze.com/2y4nolfkqac":               "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the size under the name's heading, and the second
// form carries the token the site checks its countdown against.
func TestTransFazesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
