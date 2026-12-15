package filekeeper

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"testing"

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
		"https://filekeeper.net/f0g0hkdtsjzk":               "https://filekeeper.net/f0g0hkdtsjzk",
		"http://www.filekeeper.net/F0G0HKDTSJZK/a.rar.html": "https://filekeeper.net/f0g0hkdtsjzk",
		"https://filekeeper.net/f0g0hkdtsjzk.html":          "https://filekeeper.net/f0g0hkdtsjzk",
		"https://filekeeper.net/?op=registration":           "",
		"https://filekeeper.net/f0g0hkdtsjz":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The page with the countdown box is the only one before the link, so its
// countdown and captcha are the only ones.
func TestFileKeepersOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestTheFormTheScriptPostsGoesInWithItsFields(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("f0g0hkdtsjzk", xfstest.File{Name: "fg-optional-bonus-soundtrack.bin", Body: make([]byte, 1024)})
	srv.Countdown(5)
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err != nil || p.Countdown.Seconds() != 5 {
		t.Fatalf("Open = %+v, %v; want a countdown of 5 seconds", p, err)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil || p.Direct == "" {
		t.Fatalf("the free download ended in %+v, %v", p, err)
	}
	last := srv.Posts()[0]
	if last.Get("op") != "download2" || last.Get("id") != "f0g0hkdtsjzk" || last.Get("method_free") != "Free download" || last.Get("down_direct") != "1" {
		t.Errorf("the form went in as %v", last)
	}
}
