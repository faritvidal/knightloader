package ezvn

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"slices"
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

func server(t *testing.T) *xfstest.Server {
	srv := xfstest.New(t, Site.Host, pages(t))
	srv.GoneStatus = http.StatusNotFound
	return srv
}

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://ezvn.net/ymp0gvazempj":                     "https://ezvn.net/ymp0gvazempj",
		"https://ezvn.net/ymp0gvazempj/114342-DAZ.rar.html": "https://ezvn.net/ymp0gvazempj",
		"http://www.ezvn.net/YMP0GVAZEMPJ":                  "https://ezvn.net/ymp0gvazempj",
		"https://ezvn.net/login/":                           "",
		"https://ezvn.net/ymp0gvazemp":                      "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestTheLinkCheckNamesTheFileAndFindsADeletedOneOffline(t *testing.T) {
	pause := xfs.InspectPause
	xfs.InspectPause = 0
	t.Cleanup(func() { xfs.InspectPause = pause })
	srv := server(t)
	live := srv.Add("ymp0gvazempj", xfstest.File{Name: "Fox and Badger.rar", Body: make([]byte, 3<<20)})
	r := xfs.Resolver{Site: Site, Client: xfs.NewClient(Site, srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{live, "https://ezvn.net/g0n3g0n3g0n3"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Fox and Badger.rar"},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}

func TestAFreeDownloadGoesThroughBothFormsToTheLink(t *testing.T) {
	srv := server(t)
	link := srv.Add("ymp0gvazempj", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Turnstile)
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err != nil {
		t.Fatalf("Open = %v", err)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil {
		t.Fatalf("the free form answered %v", err)
	}
	if p.Captcha == nil || p.Captcha.Kind != xfs.Turnstile {
		t.Fatalf("the second form asks %+v, want a Turnstile captcha", p.Captcha)
	}
	if p, err = p.Send(ctx, xfs.Input{Answer: xfstest.Token}); err != nil || p.Direct != srv.URL+"/d/ymp0gvazempj/a.bin" {
		t.Errorf("the second form answered %+v, %v; want the link", p, err)
	}
}

// A file over the free size cap is turned away on the page after the free
// form, which still holds a form and its captcha.
func TestAFileOverTheFreeCapIsHeldForPremium(t *testing.T) {
	srv := server(t)
	link := srv.Add("ymp0gvazempj", xfstest.File{Name: "a.bin", Body: make([]byte, 1024), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}

func TestAPremiumLoginSignsInAndDownloadsWithoutTheFreeForm(t *testing.T) {
	srv := server(t)
	link := srv.Add("ymp0gvazempj", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 1, 0), TrafficMB: 20480})
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	s, err := c.SignIn(ctx, "fox", "badger", nil)
	if err != nil {
		t.Fatalf("SignIn = %v", err)
	}
	if a, err := c.Account(ctx, s); err != nil || !a.Premium {
		t.Fatalf("Account = %+v, %v; want premium", a, err)
	}
	p, err := c.Open(ctx, s, link)
	if err != nil {
		t.Fatalf("Open = %v", err)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil || p.Direct == "" {
		t.Errorf("the premium form answered %+v, %v; want the link", p, err)
	}
}
