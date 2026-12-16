package upzur

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"net/http/httptest"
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

// site serves the script's pages with UpZur's own and its sign-in form at
// /login, where UpZur sends a visitor of /login.html.
func site(t *testing.T) (*xfstest.Server, *xfs.Client) {
	srv := xfstest.New(t, Site.Host, pages(t))
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login.html":
			http.Redirect(w, r, "/login", http.StatusMovedPermanently)
			return
		case "/login":
			r.URL.Path = "/login.html"
		}
		srv.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)
	return srv, xfs.NewClient(Site, front.URL, front.Client())
}

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://upzur.com/7brmmzgiad43":                "https://upzur.com/7brmmzgiad43",
		"https://upzur.com/7brmmzgiad43/a.mp4.mp4.html": "https://upzur.com/7brmmzgiad43",
		"http://www.upzur.com/7BRMMZGIAD43":             "https://upzur.com/7brmmzgiad43",
		"https://upzur.com/embed-7brmmzgiad43.html":     "",
		"https://upzur.com/privacypolicy":               "",
		"https://upzur.com/7brmmzgiad4":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestTheLinkCheckReadsTheWholeNameAndTheSize(t *testing.T) {
	pause := xfs.InspectPause
	xfs.InspectPause = 0
	t.Cleanup(func() { xfs.InspectPause = pause })
	srv, c := site(t)
	live := srv.Add("7brmmzgiad43", xfstest.File{Name: "My bias is Showing! Episode 10 (Finale)_new.mp4", Body: make([]byte, 700<<10)})
	r := xfs.Resolver{Site: Site, Client: c}

	got := r.Inspect(context.Background(), []string{live, "https://upzur.com/g0n3g0n3g0n3"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "My bias is Showing! Episode 10 (Finale)_new.mp4", Size: 700 << 10},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}

func TestAFreeDownloadSendsTheFormOnTheFilePageForTheLink(t *testing.T) {
	srv, c := site(t)
	link := srv.Add("7brmmzgiad43", xfstest.File{Name: "a.mp4", Body: make([]byte, 1024)})
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err != nil {
		t.Fatalf("Open = %v", err)
	}
	if p.Countdown != 0 || p.Captcha != nil {
		t.Fatalf("the file page counts down %s and asks %+v, want neither", p.Countdown, p.Captcha)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil {
		t.Fatalf("the form answered %v", err)
	}
	if want := srv.URL + "/d/7brmmzgiad43/a.mp4"; p.Direct != want {
		t.Errorf("Direct = %q, want %q", p.Direct, want)
	}
	if posts := srv.Posts(); len(posts) != 1 || posts[0].Get("op") != "download2" || posts[0].Get("adblock_detected") != "0" {
		t.Errorf("posted %v, want the second form alone, without an adblocker", posts)
	}
}

func TestAPremiumLoginSignsInAtTheSitesOwnSignInPage(t *testing.T) {
	srv, c := site(t)
	link := srv.Add("7brmmzgiad43", xfstest.File{Name: "a.mp4", Body: make([]byte, 1024)})
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 1, 0), TrafficMB: 20480})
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
