package mega4up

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
		"https://mega4upload.net/70ub7kyfh7xd":                  "https://mega4upload.net/70ub7kyfh7xd",
		"https://mega4upload.net/70ub7kyfh7xd/ReadEra.apk.html": "https://mega4upload.net/70ub7kyfh7xd",
		"https://mega4upload.com/70UB7KYFH7XD":                  "https://mega4upload.net/70ub7kyfh7xd",
		"https://www.mega4up.org/70ub7kyfh7xd":                  "https://mega4upload.net/70ub7kyfh7xd",
		"http://mega4up.com/70ub7kyfh7xd":                       "https://mega4upload.net/70ub7kyfh7xd",
		"https://mega4upload.net/?op=registration":              "",
		"https://mega4upload.net/70ub7kyfh7x":                   "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the size in the first chip under the name, and a
// deleted file answers 404.
func TestMega4upsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: 404, TrafficLeft: 20480 << 20})
}
