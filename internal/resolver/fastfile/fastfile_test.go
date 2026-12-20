package fastfile

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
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
		"https://fastfile.cc/7i8pdpotm2f5":               "https://fastfile.cc/7i8pdpotm2f5",
		"https://fastfile.cc/7i8pdpotm2f5/clip.mp4.html": "https://fastfile.cc/7i8pdpotm2f5",
		"http://www.fastfile.cc/7I8PDPOTM2F5":            "https://fastfile.cc/7i8pdpotm2f5",
		"https://fastfile.cc/?op=registration":           "",
		"https://fastfile.cc/7i8pdpotm2f":                "",
		"https://fastbit.cc/7i8pdpotm2f5":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page names the file and writes the size in a strip of its own.
func TestFastFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestAFileForPremiumUsersIsNamedAndSizedAndHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("7i8pdpotm2f5", xfstest.File{Name: "Fox & Badger.mp4", Body: make([]byte, 700<<10), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	got := xfs.Resolver{Site: Site, Client: c}.Inspect(context.Background(), []string{link})
	if want := (resolver.LinkInfo{Availability: core.AvailOnline, Name: "Fox & Badger.mp4", Size: 700 << 10}); !slices.Equal(got, []resolver.LinkInfo{want}) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
