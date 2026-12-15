package filextras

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
		"https://filextras.com/f67eu78yf7aa":                "https://filextras.com/f67eu78yf7aa",
		"https://filextras.com/f67eu78yf7aa/Fonts.rar.html": "https://filextras.com/f67eu78yf7aa",
		"http://www.filextras.com/F67EU78YF7AA":             "https://filextras.com/f67eu78yf7aa",
		"https://filextras.com/?op=login":                   "",
		"https://filextras.com/f67eu78yf7a":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The size sits under the name, below an advert that names a daily limit.
func TestFilextrasOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
