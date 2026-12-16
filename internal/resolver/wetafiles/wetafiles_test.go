package wetafiles

import (
	"context"
	"embed"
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
		"https://wetafiles.com/zzjdbb8whbb1":            "https://wetafiles.com/zzjdbb8whbb1",
		"https://wetafiles.com/zzjdbb8whbb1/a.mkv.html": "https://wetafiles.com/zzjdbb8whbb1",
		"http://www.wetafiles.com/ZZJDBB8WHBB1":         "https://wetafiles.com/zzjdbb8whbb1",
		"https://wetafiles.com/check_files/":            "",
		"https://wetafiles.com/zzjdbb8whbb":             "",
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
	live := srv.Add("zzjdbb8whbb1", xfstest.File{Name: "Fox and Badger.mkv", Body: make([]byte, 3<<20)})
	r := xfs.Resolver{Site: Site, Client: xfs.NewClient(Site, srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{live, "https://wetafiles.com/g0n3g0n3g0n3"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Fox and Badger.mkv"},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}

func TestANameCutShortIsNotTakenForTheFilesName(t *testing.T) {
	title := `<h1 class="download-title text-truncate mb-2">
                    Reply.1988.E12.&#40;NKIRI.COM&#41;.qwewiqudbweuidb&#133;
                  </h1>`
	for _, p := range Site.Patterns.Name {
		if m := p.FindStringSubmatch(title); m != nil {
			t.Errorf("read %q as the name", m[1])
		}
	}
}

func TestAFreeDownloadSendsTheFormOnTheFilePageForTheLink(t *testing.T) {
	srv := server(t)
	link := srv.Add("zzjdbb8whbb1", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	c := xfs.NewClient(Site, srv.URL, srv.Client())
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
	if want := srv.URL + "/d/zzjdbb8whbb1/a.bin"; p.Direct != want {
		t.Errorf("Direct = %q, want %q", p.Direct, want)
	}
	if posts := srv.Posts(); len(posts) != 1 || posts[0].Get("op") != "download2" {
		t.Errorf("posted %v, want the second form alone", posts)
	}
}

func TestAPremiumLoginSignsInAndDownloads(t *testing.T) {
	srv := server(t)
	link := srv.Add("zzjdbb8whbb1", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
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
