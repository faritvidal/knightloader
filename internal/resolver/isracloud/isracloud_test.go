package isracloud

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
		"https://isra.cloud/e1605gygn4he":                "https://isra.cloud/e1605gygn4he",
		"https://isra.cloud/e1605gygn4he/Album.zip.html": "https://isra.cloud/e1605gygn4he",
		"http://www.isra.cloud/E1605GYGN4HE":             "https://isra.cloud/e1605gygn4he",
		"https://isracloud.com/e1605gygn4he":             "",
		"https://isra.cloud/?op=registration":            "",
		"https://isra.cloud/e1605gygn4h":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestIsraCloudsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

// Every file is kept for Isra Pass members, and the page that says so names
// and sizes it in a card of its own.
func TestAFileForMembersIsNamedAndSizedAndHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("e1605gygn4he", xfstest.File{Name: "Fox & Badger - Live.zip", Body: make([]byte, 700<<10), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	got := xfs.Resolver{Site: Site, Client: c}.Inspect(context.Background(), []string{link})
	if want := (resolver.LinkInfo{Availability: core.AvailOnline, Name: "Fox & Badger - Live.zip", Size: 700 << 10}); !slices.Equal(got, []resolver.LinkInfo{want}) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
