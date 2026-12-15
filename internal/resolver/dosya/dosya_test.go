package dosya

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
		"https://dosya.co/03ri8vsub5ma":               "https://dosya.co/03ri8vsub5ma",
		"https://dosya.co/03ri8vsub5ma/IMG_3919.jpeg": "https://dosya.co/03ri8vsub5ma",
		"http://www.dosya.co/03RI8VSUB5MA.html":       "https://dosya.co/03ri8vsub5ma",
		"https://dosya.co/?op=registration":           "",
		"https://dosya.co/03ri8vsub5m":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page, in Turkish whatever the language cookie says, holds the
// second form with its countdown straight away.
func TestDosyasOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
