package xubster

import (
	"context"
	"embed"
	"errors"
	"io/fs"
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
		"https://xubster.com/00l9hy6pp5c8":           "https://xubster.com/00l9hy6pp5c8",
		"https://xubster.com/00l9hy6pp5c8/sbg03.mp4": "https://xubster.com/00l9hy6pp5c8",
		"http://www.xubster.com/00L9HY6PP5C8.html":   "https://xubster.com/00l9hy6pp5c8",
		"https://xubster.com/?op=payments":           "",
		"https://xubster.com/00l9hy6pp5c":            "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page names the free button "Slow Download" and sits among the
// premium plans.
func TestXubstersOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

func TestAFileForPremiumUsersOnlyIsHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("00l9hy6pp5c8", xfstest.File{Name: "badger.mp4", Body: make([]byte, 1024), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
