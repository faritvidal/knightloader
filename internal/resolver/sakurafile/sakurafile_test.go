package sakurafile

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
		"https://sakurafile.com/1s2hb238i3im":                    "https://sakurafile.com/1s2hb238i3im",
		"https://sakurafile.com/1s2hb238i3im/Maiku_v02.zip.html": "https://sakurafile.com/1s2hb238i3im",
		"http://www.sakurafile.com/1S2HB238I3IM":                 "https://sakurafile.com/1s2hb238i3im",
		"https://sakurafile.com/?op=registration":                "",
		"https://sakurafile.com/1s2hb238i3i":                     "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The second form counts down and asks for a reCAPTCHA, as the script's own
// does.
func TestSakuraFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
