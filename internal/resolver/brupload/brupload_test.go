package brupload

import (
	"context"
	"embed"
	"errors"
	"io/fs"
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

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://brupload.net/0q58chlsetve":                 "https://brupload.net/0q58chlsetve",
		"https://brupload.net/0q58chlsetve/part04.rar.html": "https://brupload.net/0q58chlsetve",
		"http://www.brupload.net/0Q58CHLSETVE":              "https://brupload.net/0q58chlsetve",
		"https://brupload.net/?op=registration":             "",
		"https://brupload.net/0q58chlsetv":                  "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page shows no size, so the link check names the file only.
func TestTheLinkCheckNamesTheFileAndFindsADeletedOneOffline(t *testing.T) {
	pause := xfs.InspectPause
	xfs.InspectPause = 0
	t.Cleanup(func() { xfs.InspectPause = pause })
	srv := xfstest.New(t, Site.Host, pages(t))
	live := srv.Add("0q58chlsetve", xfstest.File{Name: "Fox and Badger.part04.rar", Body: make([]byte, 3<<20)})
	r := xfs.Resolver{Site: Site, Client: xfs.NewClient(Site, srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{live, "https://brupload.net/g0n3g0n3g0n3"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Fox and Badger.part04.rar"},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}

func TestAFreeDownloadGoesThroughBothFormsToTheLink(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("0q58chlsetve", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Recaptcha)
	srv.Countdown(30)
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err != nil {
		t.Fatalf("Open = %v", err)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil {
		t.Fatalf("the free form answered %v", err)
	}
	if p.Countdown != 30*time.Second || p.Captcha == nil || p.Captcha.Kind != xfs.Recaptcha {
		t.Fatalf("second form counts down %s and asks %+v, want 30s and a reCAPTCHA", p.Countdown, p.Captcha)
	}
	if p, err = p.Send(ctx, xfs.Input{Answer: xfstest.Token}); err != nil {
		t.Fatalf("the second form answered %v", err)
	}
	if want := srv.URL + "/d/0q58chlsetve/a.bin"; p.Direct != want {
		t.Errorf("Direct = %q, want %q", p.Direct, want)
	}
}

// A visitor may download files up to 1 GB, and the second form says so for
// a bigger one.
func TestAFileOverTheFreeCapIsHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("0q58chlsetve", xfstest.File{Name: "badger.mkv", Body: make([]byte, 1024), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}

func TestAPremiumLoginSignsInAndDownloadsWithoutTheFreeForm(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("0q58chlsetve", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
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
