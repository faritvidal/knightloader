package extmatrix

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/extmatrix/emtest"
)

func TestFileLinksAreClaimedAndWrittenTheSameWay(t *testing.T) {
	want := "https://www.extmatrix.com/files/QCRssxD1.html"
	for _, raw := range []string{
		"https://www.extmatrix.com/files/QCRssxD1.html",
		"http://extmatrix.com/files/QCRssxD1/holiday_photos.rar.html",
		"https://www.extmatrix.com/get/QCRssxD1/holiday_photos.rar",
		"https://www.extmatrix.com/v2/files/QCRssxD1/holiday_photos.rar",
		"https://www.extmatrix.com/v2/files/QCRssxD1",
		"https://www.extmatrix.com/v2/de/files/QCRssxD1/holiday_photos.rar",
		"https://www.extmatrix.com/v2/zh-hans/files/QCRssxD1/holiday_photos.rar?ref=x",
	} {
		got, ok := Normalize(raw)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{
		"https://www.extmatrix.com/",
		"https://www.extmatrix.com/v2/premium",
		"https://www.extmatrix.com/v2/files",
		"https://www.extmatrix.com/files/QCRss-xD1.html",
		"https://www.extmatrix.com/files/QCRssxD1/holiday_photos.rar",
		"https://example.com/files/QCRssxD1.html",
		"ftp://www.extmatrix.com/files/QCRssxD1.html",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestResolvingAsksNothingAndKeepsToOneConnection(t *testing.T) {
	res, err := Resolver{}.Resolve(context.Background(), resolver.Request{URL: "https://www.extmatrix.com/v2/files/QCRssxD1/a.rar"})
	if err != nil || res.DirectURL != "https://www.extmatrix.com/files/QCRssxD1.html" || res.Connections != 1 {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
}

func newClient(srv *emtest.Server) *Client {
	c := NewClient(srv.URL, srv.URL, srv.Client())
	c.Sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

func TestTheLinkCheckerNamesSizesAndChecksEveryFile(t *testing.T) {
	srv := emtest.New(t)
	live := srv.Add("QCRssxD1", emtest.File{Name: "Holiday Photos.rar", Body: make([]byte, 1434112)})
	r := Resolver{Client: newClient(srv)}

	got := r.Inspect(context.Background(), []string{live, "https://www.extmatrix.com/files/GoneAway1.html", "https://example.com/x"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Holiday Photos.rar", Size: 1434112},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}

// answering returns an ask that answers every captcha with token and keeps
// what it was asked.
func answering(token string, asked *[]hoster.Captcha) func(context.Context, hoster.Captcha) (string, error) {
	return func(_ context.Context, c hoster.Captcha) (string, error) {
		*asked = append(*asked, c)
		return token, nil
	}
}

func TestAFreeDownloadSitsOutTheCountdownAnswersTheTurnstileAndGoesOutOnOneConnection(t *testing.T) {
	srv := emtest.New(t)
	srv.Wait = 30
	link := srv.Add("QCRssxD1", emtest.File{Name: "a.rar", Body: []byte("rar")})
	c := newClient(srv)
	var slept time.Duration
	c.Sleep = func(_ context.Context, d time.Duration) error { slept += d; return nil }
	var asked []hoster.Captcha

	l, err := c.UnlockAsking(context.Background(), link, "", answering(emtest.Token, &asked))
	if err != nil {
		t.Fatal(err)
	}
	if l.URL != srv.URL+"/get/QCRssxD1" || l.Conns != 1 || l.Name != "a.rar" || l.Size != 3 {
		t.Errorf("link = %+v", l)
	}
	if l.Headers["Cookie"] != "emsession=s-QCRssxD1" {
		t.Errorf("headers = %v, want the session the ticket came with", l.Headers)
	}
	if slept != 30*time.Second {
		t.Errorf("slept %v, want the 30 second countdown", slept)
	}
	if len(asked) != 1 || asked[0].Kind != hoster.Turnstile || asked[0].SiteKey != siteKey || asked[0].PageURL != "https://www.extmatrix.com/v2/files/QCRssxD1" {
		t.Errorf("asked %+v, want the file page's Turnstile", asked)
	}
}

func TestARefusedAnswerIsAskedAgainOnAFreshTicketBeforeTheDownloadFailsAsACaptchaOne(t *testing.T) {
	srv := emtest.New(t)
	link := srv.Add("QCRssxD1", emtest.File{Name: "a.rar", Body: []byte("rar")})
	var asked []hoster.Captcha

	_, err := newClient(srv).UnlockAsking(context.Background(), link, "", answering("wrong", &asked))
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonCaptcha {
		t.Errorf("err = %v, want a captcha refusal", err)
	}
	if len(asked) != maxTries {
		t.Errorf("asked %d times, want %d", len(asked), maxTries)
	}
}

func TestAnExpiredTicketIsReplacedWithAFreshOne(t *testing.T) {
	srv := emtest.New(t)
	srv.ExpireTickets = 1
	link := srv.Add("QCRssxD1", emtest.File{Name: "a.rar", Body: []byte("rar")})
	var asked []hoster.Captcha

	l, err := newClient(srv).UnlockAsking(context.Background(), link, "", answering(emtest.Token, &asked))
	if err != nil || l.URL == "" || len(asked) != 2 {
		t.Errorf("link = %+v, err = %v after %d captchas, want the link on the second ticket", l, err, len(asked))
	}
}

func TestACaptchaNobodyAnswersStopsTheUnlock(t *testing.T) {
	srv := emtest.New(t)
	link := srv.Add("QCRssxD1", emtest.File{Name: "a.rar", Body: []byte("rar")})
	_, err := newClient(srv).Unlock(context.Background(), link, "")
	if !errors.Is(err, hoster.ErrNoAnswer) || len(srv.Answers()) != 0 {
		t.Errorf("err = %v after %d link calls, want no answer and no call", err, len(srv.Answers()))
	}
}

func TestAPremiumKeyGetsTheLinkFromTheAPIWithoutACaptcha(t *testing.T) {
	srv := emtest.New(t)
	link := srv.Add("QCRssxD1", emtest.File{Name: "a.rar", Body: []byte("rar")})
	c := newClient(srv)
	c.Key = func() string { return emtest.Key }
	var asked []hoster.Captcha

	l, err := c.UnlockAsking(context.Background(), link, "", answering(emtest.Token, &asked))
	if err != nil || l.URL != srv.URL+"/get/QCRssxD1?premium=1" || l.Conns != 1 {
		t.Errorf("link = %+v, err = %v", l, err)
	}
	if len(asked) != 0 {
		t.Errorf("asked %+v on a premium key", asked)
	}
}

func TestAKeyTheAPIAnswersWithNothingFallsBackToTheFreeDownload(t *testing.T) {
	srv := emtest.New(t)
	link := srv.Add("QCRssxD1", emtest.File{Name: "a.rar", Body: []byte("rar")})
	c := newClient(srv)
	c.Key = func() string { return "free-account-key" }
	var asked []hoster.Captcha

	l, err := c.UnlockAsking(context.Background(), link, "", answering(emtest.Token, &asked))
	if err != nil || l.URL != srv.URL+"/get/QCRssxD1" || len(asked) != 1 {
		t.Errorf("link = %+v, err = %v after %d captchas, want the free link", l, err, len(asked))
	}
}

func TestADownloadThatCannotGoAheadFailsWithItsCause(t *testing.T) {
	for _, c := range []struct {
		name    string
		file    *emtest.File
		limited bool
		check   func(error) bool
	}{
		{name: "gone", check: hoster.IsGone},
		{name: "premium only", file: &emtest.File{Name: "a.rar", PremiumOnly: true}, check: func(err error) bool {
			var r *hoster.Refusal
			return errors.As(err, &r) && r.Reason == core.ReasonAuth
		}},
		{name: "limit", file: &emtest.File{Name: "a.rar"}, limited: true, check: func(err error) bool {
			var w *hoster.WaitError
			return errors.As(err, &w) && w.Reason == core.ReasonLimit && w.Wait == limitWait
		}},
		{name: "unavailable", file: &emtest.File{Name: "a.rar", Unavailable: true}, check: func(err error) bool {
			var w *hoster.WaitError
			return errors.As(err, &w) && w.Reason == core.ReasonUnavailable
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := emtest.New(t)
			srv.Limited = c.limited
			link := "https://www.extmatrix.com/files/QCRssxD1.html"
			if c.file != nil {
				link = srv.Add("QCRssxD1", *c.file)
			}
			var asked []hoster.Captcha
			_, err := newClient(srv).UnlockAsking(context.Background(), link, "", answering(emtest.Token, &asked))
			if !c.check(err) {
				t.Errorf("err = %v", err)
			}
			if len(asked) != 0 {
				t.Errorf("asked %+v for a download that cannot go ahead", asked)
			}
		})
	}
}

func TestARefusalTheSiteGivesAPauseForIsAWait(t *testing.T) {
	err := refusal(&apiError{Status: 429, Code: "wait_required", Details: details{RetryAfter: 90}})
	var w *hoster.WaitError
	if !errors.As(err, &w) || w.Wait != 90*time.Second {
		t.Errorf("err = %v, want a wait of 90 s", err)
	}
}

func TestTheBackendDownloadsAnExtMatrixLinkThroughTheCaptcha(t *testing.T) {
	srv := emtest.New(t)
	link := srv.Add("QCRssxD1", emtest.File{Name: "a.rar", Body: []byte("rar")})
	got := make(chan string, 1)
	b := hoster.NewBackend("ExtMatrix", newClient(srv), engine{got}, func(string, core.Update) {})
	b.Solve = func(context.Context, string, hoster.Captcha) (string, error) { return emtest.Token, nil }

	b.Download("t1", link, nil, 4)
	select {
	case u := <-got:
		if !strings.HasPrefix(u, srv.URL+"/get/") {
			t.Errorf("handed on %q", u)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was handed on")
	}
}

type engine struct{ got chan string }

func (e engine) HandoverHeaders(_, url string, _ map[string]string, _ int, _ func(context.Context) (string, map[string]string, error)) {
	e.got <- url
}
func (engine) Pause(string)        {}
func (engine) Resume(string)       {}
func (engine) Remove(string, bool) {}
