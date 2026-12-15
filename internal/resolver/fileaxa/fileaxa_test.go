package fileaxa

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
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
		"https://fileaxa.com/r825c4igyh6u":                "https://fileaxa.com/r825c4igyh6u",
		"https://fileaxa.com/r825c4igyh6u/part1.rar.html": "https://fileaxa.com/r825c4igyh6u",
		"http://www.fileaxa.com/R825C4IGYH6U":             "https://fileaxa.com/r825c4igyh6u",
		"https://fileaxa.com/download":                    "",
		"https://fileaxa.com/?op=registration":            "",
		"https://fileaxa.com/r825c4igyh6":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page names the file under a heading of its own and writes the
// size beside the link. Its forms go to the site's download page.
func TestFileAxasOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestAFileOverTheFreeCapIsHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("r825c4igyh6u", xfstest.File{Name: "badger.rar", Body: make([]byte, 1024), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
