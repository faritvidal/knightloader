package cloudghost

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

func server(t *testing.T) *xfstest.Server {
	srv := xfstest.New(t, Site.Host, pages(t))
	return srv
}

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://cloudghost.net/fxxkbro651rq":                  "https://cloudghost.net/fxxkbro651rq",
		"https://www.cloudghost.net/fxxkbro651rq.html":         "https://cloudghost.net/fxxkbro651rq",
		"http://www.cloudghost.net/FXXKBRO651RQ/Fox.part3.rar": "https://cloudghost.net/fxxkbro651rq",
		"https://elephantafiles.com/fxxkbro651rq":              "https://cloudghost.net/fxxkbro651rq",
		"https://cloudghost.net/download":                      "",
		"https://cloudghost.net/fxxkbro651r":                   "",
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
	live := srv.Add("fxxkbro651rq", xfstest.File{Name: "Fox and Badger.rar", Body: make([]byte, 3<<20)})
	r := xfs.Resolver{Site: Site, Client: xfs.NewClient(Site, srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{live, "https://cloudghost.net/g0n3g0n3g0n3"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Fox and Badger.rar"},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}

// The second form asks for nothing, and the size it shows is the one the
// task keeps.
func TestAFreeDownloadGoesThroughBothFormsToTheLink(t *testing.T) {
	srv := server(t)
	link := srv.Add("fxxkbro651rq", xfstest.File{Name: "a.bin", Body: make([]byte, 53<<10)})
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err != nil {
		t.Fatalf("Open = %v", err)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil {
		t.Fatalf("the free form answered %v", err)
	}
	if p.Captcha != nil || p.Countdown != 0 || p.Size != 53<<10 {
		t.Fatalf("the second form asks %+v, counts down %s and sizes %d, want nothing and 53 KB", p.Captcha, p.Countdown, p.Size)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil || p.Direct != srv.URL+"/d/fxxkbro651rq/a.bin" {
		t.Errorf("the second form answered %+v, %v; want the link", p, err)
	}
}

// The page that turns a free visitor away names and sizes the file in its
// heading.
func TestAFileKeptForPremiumIsNamedAndSizedAndHeldBack(t *testing.T) {
	srv := server(t)
	link := srv.Add("fxxkbro651rq", xfstest.File{Name: "Fox & Badger.rar", Body: make([]byte, 700<<10), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	got := xfs.Resolver{Site: Site, Client: c}.Inspect(context.Background(), []string{link})
	if want := (resolver.LinkInfo{Availability: core.AvailOnline, Name: "Fox & Badger.rar", Size: 700 << 10}); !slices.Equal(got, []resolver.LinkInfo{want}) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}

func TestAPremiumLoginSignsInAndDownloadsWithoutTheFreeForm(t *testing.T) {
	srv := server(t)
	link := srv.Add("fxxkbro651rq", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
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
