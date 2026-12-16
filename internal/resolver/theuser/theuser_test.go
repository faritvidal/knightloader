package theuser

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
		"https://theuser.cloud/5q3w3uuh2bho":               "https://theuser.cloud/5q3w3uuh2bho",
		"http://www.theuser.cloud/5Q3W3UUH2BHO/a.rar.html": "https://theuser.cloud/5q3w3uuh2bho",
		"https://theuser.cloud/5q3w3uuh2bho.html":          "https://theuser.cloud/5q3w3uuh2bho",
		"https://theuser.cloud/?op=registration":           "",
		"https://theuser.cloud/5q3w3uuh2bh":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The second form is on the file page, so its countdown and captcha are the
// only ones.
func TestTheuserCloudsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestTheDigitCaptchaOnTheFilePageIsReadOffThePage(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("5q3w3uuh2bho", xfstest.File{Name: "BetterDisplay 4.0.4.dmg", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Plain)
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err == nil {
		p, err = p.Send(ctx, xfs.Input{})
	}
	if err != nil || p.Direct == "" {
		t.Fatalf("the free download ended in %+v, %v", p, err)
	}
	if posts := srv.Posts(); posts[len(posts)-1].Get("code") != xfstest.Code {
		t.Errorf("the form went in as %v", posts[len(posts)-1])
	}
}
