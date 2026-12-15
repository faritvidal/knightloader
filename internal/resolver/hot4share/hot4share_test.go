package hot4share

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
		"https://hot4share.com/uqf1tkpuhau0":                   "https://hot4share.com/uqf1tkpuhau0",
		"https://hot4share.com/uqf1tkpuhau0.html":              "https://hot4share.com/uqf1tkpuhau0",
		"http://www.hot4share.com/UQF1TKPUHAU0/Fox_Badger.zip": "https://hot4share.com/uqf1tkpuhau0",
		"https://hot4share.com/login/":                         "",
		"https://hot4share.com/?op=registration":               "",
		"https://hot4share.com/uqf1tkpuhau":                    "",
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
	live := srv.Add("uqf1tkpuhau0", xfstest.File{Name: "Fox and Badger Sketches.pdf", Body: make([]byte, 3<<20)})
	r := xfs.Resolver{Site: Site, Client: xfs.NewClient(Site, srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{live, "https://hot4share.com/g0n3g0n3g0n3"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Fox and Badger Sketches.pdf"},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}

// The free form leads to the second form with its countdown and captcha, and
// that one to the link.
func TestAFreeDownloadGoesThroughBothFormsToTheLink(t *testing.T) {
	srv := server(t)
	link := srv.Add("uqf1tkpuhau0", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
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
	if want := srv.URL + "/d/uqf1tkpuhau0/a.bin"; p.Direct != want {
		t.Errorf("Direct = %q, want %q", p.Direct, want)
	}
}

// The page that turns a free visitor away names and sizes the file under the
// same heading as the page after the free form.
func TestAFileKeptForPremiumIsNamedAndSizedAndHeldBack(t *testing.T) {
	srv := server(t)
	link := srv.Add("uqf1tkpuhau0", xfstest.File{Name: "Fox & Badger.rar", Body: make([]byte, 700<<10), PremiumOnly: true})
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
	link := srv.Add("uqf1tkpuhau0", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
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
