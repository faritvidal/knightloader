package datanodes

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"testing"
	"time"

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
		"https://datanodes.to/09m8vjxzvmnc":                "https://datanodes.to/09m8vjxzvmnc",
		"http://www.datanodes.to/09M8VJXZVMNC/a.part3.rar": "https://datanodes.to/09m8vjxzvmnc",
		"https://datanodes.to/09m8vjxzvmnc.html":           "https://datanodes.to/09m8vjxzvmnc",
		"https://datanodes.to/?op=registration":            "",
		"https://datanodes.to/09m8vjxzvmn":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestDataNodesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound})
}

func TestTheSecondFormGoesInAsTheScriptPostsIt(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("09m8vjxzvmnc", xfstest.File{Name: "a.part3.rar", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Turnstile)
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err != nil {
		t.Fatal(err)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil || p.Captcha == nil || p.Captcha.Kind != xfs.Turnstile {
		t.Fatalf("the first form led to %+v, %v; want the second form with its Turnstile check", p, err)
	}
	if p, err = p.Send(ctx, xfs.Input{Answer: xfstest.Token}); err != nil || p.Direct != srv.URL+"/d/09m8vjxzvmnc/a.part3.rar" {
		t.Fatalf("the second form led to %+v, %v", p, err)
	}
	posts := srv.Posts()
	last := posts[len(posts)-1]
	if last.Get("g_captch__a") != "1" || last.Get("dl_token") == "" || last.Get("method_free") != "Free Download >>" {
		t.Errorf("the second form went in as %v", last)
	}
}

func TestTheSecondFormIsMultipartWithTheScriptsHeader(t *testing.T) {
	f := xfs.Form{Op: "download2"}
	adjust(&f, "")
	if !f.Multipart || f.Header.Get("X-Dn-Dl") != "1" {
		t.Errorf("the second form goes in as %+v", f)
	}
	f = xfs.Form{Op: "download1"}
	adjust(&f, "")
	if f.Multipart || f.Header != nil {
		t.Errorf("the first form goes in as %+v", f)
	}
}

func TestAFailedRobotCheckIsAWrongAnswerToTheCaptcha(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("09m8vjxzvmnc", xfstest.File{Name: "a.part3.rar", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Turnstile)
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err == nil {
		p, err = p.Send(ctx, xfs.Input{})
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send(ctx, xfs.Input{Answer: "wrong"}); !errors.Is(err, xfs.ErrCaptchaRefused) {
		t.Errorf("a refused check ended in %v, want %v", err, xfs.ErrCaptchaRefused)
	}
}

func TestAPlainLinkInTheAnswerIsTakenAsItIs(t *testing.T) {
	got := answer(`{"url":"https://dl2.datanodes.to/d/abc/a%20b.rar"}`)
	if want := `<a class="dn-file" href="https://dl2.datanodes.to/d/abc/a%20b.rar">Download</a>`; got != want {
		t.Errorf("answer = %s, want %s", got, want)
	}
}

func TestThePlanRunsOutOnTheDayAfterValidUntil(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	a := readAccount(`<p>Valid until <span class="font-semibold">Jan 9, 2027</span></p>`, now)
	if !a.Premium || a.Expires.Format(time.DateTime) != "2027-01-09 23:59:59" {
		t.Errorf("readAccount = %+v", a)
	}
}
