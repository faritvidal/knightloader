package elitefile

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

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
		"https://elitefile.net/wwd9ns078ohe":                  "https://elitefile.net/wwd9ns078ohe",
		"https://elitefile.net/wwd9ns078ohe/pics.rar.html":    "https://elitefile.net/wwd9ns078ohe",
		"http://www.elitefile.net/WWD9NS078OHE":               "https://elitefile.net/wwd9ns078ohe",
		"https://elitefile.net/download":                      "",
		"https://elitefile.net/?op=register&next=7fvvxc7f2xk": "",
		"https://elitefile.net/wwd9ns078oh":                   "",
		"https://elfile.net/wwd9ns078ohe":                     "https://elitefile.net/wwd9ns078ohe",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestEliteFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

// A file is kept for premium accounts, and the page that says so names and
// sizes it in its heading.
func TestAFileForPremiumIsNamedAndSizedAndHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("wwd9ns078ohe", xfstest.File{Name: "Fox & Badger.rar", Body: make([]byte, 700<<10), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	got := xfs.Resolver{Site: Site, Client: c}.Inspect(context.Background(), []string{link})
	if want := (resolver.LinkInfo{Availability: core.AvailOnline, Name: "Fox & Badger.rar", Size: 700 << 10}); !slices.Equal(got, []resolver.LinkInfo{want}) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}

func TestTheSignInStaysOffThePageThatSetsItsCookieByScript(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 1, 0), TrafficMB: 1024})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	if _, err := c.SignIn(context.Background(), "fox", "badger", nil); err != nil {
		t.Fatalf("SignIn = %v", err)
	}
	for _, r := range srv.Requests() {
		if strings.Contains(r, "/login.html") {
			t.Errorf("the client asked for %s", r)
		}
	}
}
