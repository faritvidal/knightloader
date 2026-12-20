package datavaults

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
		"https://datavaults.co/2o9as5rd6ll1":              "https://datavaults.co/2o9as5rd6ll1",
		"https://datavaults.co/2o9as5rd6ll1/Fox.zip.html": "https://datavaults.co/2o9as5rd6ll1",
		"http://www.datavaults.co/2O9AS5RD6LL1":           "https://datavaults.co/2o9as5rd6ll1",
		"https://datavaults.co/login/":                    "",
		"https://datavaults.co/?op=registration":          "",
		"https://datavaults.co/2o9as5rd6ll":               "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the size under a label of its own, and the second
// form spreads its countdown over several lines.
func TestDataVaultsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
