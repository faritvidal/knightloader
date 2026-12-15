package filezz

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
		"https://filezz.cloud/02e1905u9bms":               "https://filezz.cloud/02e1905u9bms",
		"http://www.filezz.cloud/02E1905U9BMS/a.avi.html": "https://filezz.cloud/02e1905u9bms",
		"https://filezz.cloud/02e1905u9bms.html":          "https://filezz.cloud/02e1905u9bms",
		"https://filezz.cloud/?op=registration":           "",
		"https://filezz.cloud/02e1905u9bm":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestAFileForSaleIsCheckedButKeptForALogin(t *testing.T) {
	pause := xfs.InspectPause
	xfs.InspectPause = 0
	t.Cleanup(func() { xfs.InspectPause = pause })
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("02e1905u9bms", xfstest.File{Name: "PizzaLinks.txt", Body: make([]byte, 552), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	r := xfs.Resolver{Site: Site, Client: c}
	got := r.Inspect(context.Background(), []string{link, "https://filezz.cloud/g0n3g0n3g0n3"})
	want := []resolver.LinkInfo{{Availability: core.AvailOnline, Name: "PizzaLinks.txt", Size: 552}, {Availability: core.AvailOffline}}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open without a login = %v, want it kept for premium", err)
	}
}

func TestAPremiumLoginDownloadsAFileForSale(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("02e1905u9bms", xfstest.File{Name: "PizzaLinks.txt", Body: make([]byte, 552), PremiumOnly: true})
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 1, 0)})
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	s, err := c.SignIn(ctx, "fox", "badger", nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.Open(ctx, s, link)
	if err == nil && p.Direct == "" {
		p, err = p.Send(ctx, xfs.Input{})
	}
	if err != nil || p.Direct != srv.URL+"/d/02e1905u9bms/PizzaLinks.txt" {
		t.Errorf("the premium download ended in %+v, %v", p, err)
	}
}

func TestTheHeadingNamesTheFileWithoutTheSizeBesideIt(t *testing.T) {
	page := `<a class="navbar-brand" href="#"><i class="fas fa-file me-2"></i>91xx.avi (399.5 MB)</a>`
	if m := Site.Patterns.Name[0].FindStringSubmatch(page); m == nil || m[1] != "91xx.avi" {
		t.Errorf("name = %q", m)
	}
	if m := Site.Patterns.Size[1].FindStringSubmatch(page); m == nil || m[1] != "399.5" || m[2] != "MB" {
		t.Errorf("size = %q", m)
	}
}
