package subyshare

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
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
		"https://subyshare.com/pwe4o93gwu9j":                 "https://subyshare.com/pwe4o93gwu9j",
		"https://subyshare.com/pwe4o93gwu9j.html":            "https://subyshare.com/pwe4o93gwu9j",
		"http://www.subyshare.com/PWE4O93GWU9J/fox.zip.html": "https://subyshare.com/pwe4o93gwu9j",
		"https://subyshare.com/premium.html":                 "",
		"https://subyshare.com/?op=registration":             "",
		"https://subyshare.com/pwe4o93gwu9":                  "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The circles beside both forms that show how long the download would take
// are not counted down, the second form's own countdown is.
func TestSubyShareOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestThePictureCaptchaOfTheSecondFormIsShownAndItsAnswerSent(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("pwe4o93gwu9j", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Image)
	srv.Countdown(60)
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err != nil {
		t.Fatalf("Open = %v", err)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil {
		t.Fatalf("the free form answered %v", err)
	}
	if p.Countdown != 60*time.Second || p.Captcha == nil || p.Captcha.Kind != xfs.Image || !bytes.Equal(p.Captcha.Image, xfstest.Picture) {
		t.Fatalf("second form counts down %s and asks %+v, want 60s and the picture", p.Countdown, p.Captcha)
	}
	if p, err = p.Send(ctx, xfs.Input{Answer: xfstest.Code}); err != nil || p.Direct == "" {
		t.Errorf("the second form answered %+v, %v; want the link", p, err)
	}
}

func TestAFileOverTheFreeLimitIsHeldForPremium(t *testing.T) {
	page, err := testdata.ReadFile("testdata/upgrade.html")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(page) }))
	t.Cleanup(srv.Close)
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	p, err := c.Open(context.Background(), c.NewSession(), "https://subyshare.com/pwe4o93gwu9j")
	if !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Fatalf("Open = %v, want the file held for premium", err)
	}
	if p.Name != "Fox and Badger.zip" || p.Size != 3113851290 {
		t.Errorf("the page names %q of %d bytes", p.Name, p.Size)
	}
}
