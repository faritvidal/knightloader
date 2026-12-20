package exload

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
		"https://ex-load.com/vvdjsnyklcsq":                "https://ex-load.com/vvdjsnyklcsq",
		"https://ex-load.com/vvdjsnyklcsq/Fox.rar.html":   "https://ex-load.com/vvdjsnyklcsq",
		"http://www.ex-load.com/VVDJSNYKLCSQ":             "https://ex-load.com/vvdjsnyklcsq",
		"https://fs32.ex-load.com/d/vvdjsnyklcsq/Fox.rar": "",
		"https://ex-load.com/?op=registration":            "",
		"https://ex-load.com/vvdjsnyklcs":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the free form with its countdown and captcha straight
// away, the captcha inside a template the page fills in on a click.
func TestExLoadsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, LoginCaptcha: true, TrafficLeft: 20480 << 20})
}

// The page that keeps a file for premium accounts still names and sizes it.
func TestAFileForPremiumIsNamedAndSizedAndHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("vvdjsnyklcsq", xfstest.File{Name: "Fox & Badger.rar", Body: make([]byte, 700<<10), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	got := xfs.Resolver{Site: Site, Client: c}.Inspect(context.Background(), []string{link})
	if want := (resolver.LinkInfo{Availability: core.AvailOnline, Name: "Fox & Badger.rar", Size: 700 << 10}); !slices.Equal(got, []resolver.LinkInfo{want}) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
