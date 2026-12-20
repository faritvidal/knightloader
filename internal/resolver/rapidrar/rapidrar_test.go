package rapidrar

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
		"https://rapidrar.com/xsx855pyhoqk":            "https://rapidrar.com/xsx855pyhoqk",
		"https://rapidrar.com/xsx855pyhoqk/a.srt.html": "https://rapidrar.com/xsx855pyhoqk",
		"http://www.rapidrar.com/XSX855PYHOQK":         "https://rapidrar.com/xsx855pyhoqk",
		"https://rapidrar.online/xsx855pyhoqk":         "",
		"https://rapidrar.xyz/xsx855pyhoqk":            "",
		"https://rapidrar.com/?op=registration":        "",
		"https://rapidrar.com/xsx855pyhoq":             "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The size follows the link in brackets inside the line that names it.
func TestRapidRARsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
