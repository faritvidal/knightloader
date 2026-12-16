package florenfile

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
		"https://florenfile.com/l773pla8sx6o":                "https://florenfile.com/l773pla8sx6o",
		"https://florenfile.com/l773pla8sx6o/v1.01.rar.html": "https://florenfile.com/l773pla8sx6o",
		"http://www.florenfile.com/L773PLA8SX6O":             "https://florenfile.com/l773pla8sx6o",
		"https://florenfile.com/?op=payments":                "",
		"https://florenfile.com/l773pla8sx6":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the size in a span under the name and holds the
// free button only.
func TestFlorenfilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
