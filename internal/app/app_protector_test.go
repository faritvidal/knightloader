package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/captcha"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/protector"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// siteAt sends every request to srv, or fails each with err.
type siteAt struct {
	srv *httptest.Server
	err error
}

func (s siteAt) RoundTrip(req *http.Request) (*http.Response, error) {
	if s.err != nil {
		return nil, s.err
	}
	r := req.Clone(req.Context())
	u, _ := url.Parse(s.srv.URL)
	r.URL.Scheme, r.URL.Host = u.Scheme, u.Host
	resp, err := http.DefaultTransport.RoundTrip(r)
	if resp != nil {
		resp.Request = req
	}
	return resp, err
}

func withProtector(a *App, rt http.RoundTripper) {
	a.protectorOnce.Do(func() {})
	a.protectors = &protector.Opener{
		NewClient: func() *http.Client { return &http.Client{Transport: rt} },
		Ask:       protectorAsker{a},
	}
}

const keeplinksPage = `<div class="co_form_title">Live Link</div>
<lable class="numlive nodisplay"><a href="https://example.com/files/part1.rar">x</a></label>
<lable class="numlive nodisplay"><a href="https://example.com/files/part2.rar">x</a></label>`

func TestAPastedProtectorPageBecomesItsLinks(t *testing.T) {
	a := newCrawlApp(t, false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(keeplinksPage))
	}))
	t.Cleanup(srv.Close)
	withProtector(a, siteAt{srv: srv})

	page := "https://www.keeplinks.org/p16/5f1c2a3b4d5e6"
	if created := a.AddLinks([]string{page}, ""); len(created) != 0 {
		t.Fatalf("staged %d tasks at once, want the page opened in the background", len(created))
	}
	waitFor(t, "the links behind the page", func() bool { return len(a.Tasks()) == 2 })
	var got []string
	for _, task := range a.Tasks() {
		got = append(got, task.URL)
	}
	slices.Sort(got)
	if want := []string{"https://example.com/files/part1.rar", "https://example.com/files/part2.rar"}; !slices.Equal(got, want) {
		t.Errorf("staged %q, want %q", got, want)
	}
}

func TestAnUnreadableProtectorPageWithoutJDIsListedAsNotAdded(t *testing.T) {
	a := newCrawlApp(t, false)
	withProtector(a, siteAt{err: httpx.ErrBrowserCheck})

	page := "https://filecrypt.cc/Container/ABCDEF1234.html"
	a.AddLinks([]string{page}, "")
	waitFor(t, "the page to be given up on", func() bool { return len(a.SkippedLinks()) == 1 })
	s := a.SkippedLinks()[0]
	if s.Kind != "protector" || s.Code != "protectorUnreadable" || s.Params["host"] != "filecrypt.cc" {
		t.Errorf("skipped = %+v", s)
	}
}

// protectorJD opens a protector page the way JD's crawler does, into the
// links behind it.
type protectorJD struct {
	containerJD
	got chan string
}

func (j *protectorJD) AddContainer(_ context.Context, raw, _ string, _ time.Duration) ([]resolver.Result, error) {
	j.got <- raw
	return []resolver.Result{{DirectURL: "https://example.com/files/from-jd.rar", Name: "from-jd.rar"}}, nil
}

func TestAnUnreadableProtectorPageGoesToJD(t *testing.T) {
	a := newCrawlApp(t, false)
	j := &protectorJD{got: make(chan string, 1)}
	a.bmu.Lock()
	a.jd = j
	a.bmu.Unlock()
	withProtector(a, siteAt{err: httpx.ErrBrowserCheck})

	page := "https://filecrypt.cc/Container/ABCDEF1234.html"
	a.AddLinks([]string{page}, "")
	select {
	case got := <-j.got:
		if got != page {
			t.Errorf("JD was given %q, want the page", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the page never reached JD")
	}
	waitFor(t, "JD's links", func() bool { return len(a.Tasks()) == 1 })
	if n := len(a.SkippedLinks()); n != 0 {
		t.Errorf("%d links listed as not added", n)
	}
}

func TestAFolderPasswordIsAskedThroughTheCaptchaPrompt(t *testing.T) {
	a := newCrawlApp(t, false)
	got := make(chan string, 1)
	go func() {
		pw, err := protectorAsker{a}.Password(context.Background(), "filecrypt.cc", "Example Folder", true)
		if err != nil {
			t.Error(err)
		}
		got <- pw
	}()
	var c captcha.Challenge
	waitFor(t, "the password prompt", func() bool {
		list := a.RefreshCaptchas(context.Background())
		if len(list) == 1 {
			c = list[0]
		}
		return len(list) == 1
	})
	p, ok := c.Payload.(*captcha.PasswordPayload)
	if c.Kind != captcha.KindPassword || !ok || p.Folder != "Example Folder" || !p.Wrong || c.Host != "filecrypt.cc" {
		t.Fatalf("prompt = %+v", c)
	}
	if _, err := a.AnswerCaptcha(context.Background(), c.ID, "secret"); err != nil {
		t.Fatal(err)
	}
	if pw := <-got; pw != "secret" {
		t.Errorf("password = %q", pw)
	}
}
