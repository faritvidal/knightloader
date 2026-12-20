package rarlink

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
		"https://rarlink.com/b70xm5q9830l":                                    "https://rarlink.com/b70xm5q9830l",
		"https://www.rarlink.com/b70xm5q9830l/Hacxx_str3ssed_booter.rar.html": "https://rarlink.com/b70xm5q9830l",
		"http://www.rarlink.com/B70XM5Q9830L":                                 "https://rarlink.com/b70xm5q9830l",
		"https://www.rarlink.com/?op=registration":                            "",
		"https://www.rarlink.com/b70xm5q9830":                                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the size after "File size:", offers the free button
// disabled until its script counts down, and the second form asks for a
// Turnstile check.
func TestRarlinksOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: 404, TrafficLeft: 20480 << 20})
}
