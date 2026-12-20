package daofile

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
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
		"https://daofile.com/tti25swshm0t":                 "https://daofile.com/tti25swshm0t",
		"https://daofile.com/tti25swshm0t/937619.rar.html": "https://daofile.com/tti25swshm0t",
		"http://dsht.link/TTI25SWSHM0T":                    "https://daofile.com/tti25swshm0t",
		"https://daofile.com/buy-premium.html":             "",
		"https://daofile.com/tti25swshm0":                  "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page names the file in a plain heading and writes the size
// after a disk icon.
func TestDaofilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

func TestAPremiumFileIsNamedAndHeldForPremium(t *testing.T) {
	pause := xfs.InspectPause
	xfs.InspectPause = 0
	t.Cleanup(func() { xfs.InspectPause = pause })
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("tti25swshm0t", xfstest.File{Name: "937619.rar", Body: make([]byte, 3<<20), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	r := xfs.Resolver{Site: Site, Client: c}
	want := []resolver.LinkInfo{{Availability: core.AvailOnline, Name: "937619.rar", Size: 3 << 20}}
	if got := r.Inspect(context.Background(), []string{link}); !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
