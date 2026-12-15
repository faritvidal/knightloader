package worldfiles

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
		"https://world-files.com/1t3eofdnf7sw":            "https://world-files.com/1t3eofdnf7sw",
		"https://world-files.com/1t3eofdnf7sw/a.rar.html": "https://world-files.com/1t3eofdnf7sw",
		"http://www.world-files.com/1T3EOFDNF7SW":         "https://world-files.com/1t3eofdnf7sw",
		"https://upl.wf/1t3eofdnf7sw":                     "",
		"https://dlwf.link/1t3eofdnf7sw":                  "",
		"https://world-files.com/?op=registration":        "",
		"https://world-files.com/1t3eofdnf7s":             "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the free form straight away and writes the size in a
// panel beside the name.
func TestWorldFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

// A file whose free downloads are used up says so in the form, under the
// same panel.

func TestAFileThatReachedItsFreeDownloadsIsNamedAndSizedAndHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("1t3eofdnf7sw", xfstest.File{Name: "Fox & Badger.rar", Body: make([]byte, 700<<10), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	got := xfs.Resolver{Site: Site, Client: c}.Inspect(context.Background(), []string{link})
	if want := (resolver.LinkInfo{Availability: core.AvailOnline, Name: "Fox & Badger.rar", Size: 700 << 10}); !slices.Equal(got, []resolver.LinkInfo{want}) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
