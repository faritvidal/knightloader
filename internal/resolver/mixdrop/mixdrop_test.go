package mixdrop

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// fakeSite is a stand-in for Mixdrop: /f/free is a file, every other id is gone,
// and the download page hands out a link once it gets the token answer.
type fakeSite struct {
	*httptest.Server
	answer  string // the JSON the download page answers a ticket with
	tickets atomic.Int32
	form    map[string]string
}

func newSite(t *testing.T) *fakeSite {
	t.Helper()
	s := &fakeSite{answer: `{"type":"success","url":"//s-delivery9.mxcontent.net/v/0a1b2c3d.mp4?s=x&e=1&_t=2"}`}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serve := func(name string) {
			b, err := os.ReadFile("testdata/" + name)
			if err != nil {
				t.Error(err)
			}
			_, _ = w.Write(b)
		}
		switch {
		case r.URL.Path == "/js/script.v2.3.0.min.js":
			serve("script.js")
		case r.URL.Path != "/f/free":
			serve("gone.html")
		case r.Method == http.MethodPost:
			s.tickets.Add(1)
			_ = r.ParseForm()
			s.form = map[string]string{"a": r.PostForm.Get("a"), "csrf": r.PostForm.Get("csrf"), "token": r.PostForm.Get("token"),
				"xhr": r.Header.Get("X-Requested-With")}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(s.answer))
		case r.URL.RawQuery == "download":
			serve("download.html")
		default:
			serve("file.html")
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func answering(token string, seen *hoster.Captcha) func(context.Context, hoster.Captcha) (string, error) {
	return func(_ context.Context, c hoster.Captcha) (string, error) {
		*seen = c
		return token, nil
	}
}

func TestFileAndEmbedLinksOfEveryDomainAreClaimedAsOneFile(t *testing.T) {
	for raw, want := range map[string]string{
		"https://mixdrop.ag/f/l7exmzplfqdoxqx":                 "https://mixdrop.ag/f/l7exmzplfqdoxqx",
		"https://mxdrop.click/f/l7exmzplfqdoxqx/Sintel.mp4":    "https://mixdrop.ag/f/l7exmzplfqdoxqx",
		"https://m1xdrop.bz/emb/l7exmzplfqdoxqx":               "https://mixdrop.ag/f/l7exmzplfqdoxqx",
		"http://www.mixdroop.co/e/l7exmzplfqdoxqx":             "https://mixdrop.ag/f/l7exmzplfqdoxqx",
		"https://mixdrop.ag/f/l7exmzplfqdoxqx?download":        "https://mixdrop.ag/f/l7exmzplfqdoxqx",
		"https://mixdrop.ag/":                                  "",
		"https://mixdrop.ag/terms":                             "",
		"https://example.com/f/l7exmzplfqdoxqx":                "",
		"https://s-delivery9.mxcontent.net/v/0a1b2c3d.mp4?s=x": "",
	} {
		got, ok := Normalize(raw)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func TestTheFilePageNamesAndSizesTheFile(t *testing.T) {
	s := newSite(t)
	pause := InspectPause
	InspectPause = 0
	t.Cleanup(func() { InspectPause = pause })
	r := Resolver{Client: NewClient(s.URL, s.Client())}

	got := r.Inspect(context.Background(), []string{"https://mixdrop.ag/f/free", "https://mixdrop.ag/f/missing", "https://example.com/x"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Sintel.2010.1080p.mp4", Size: 1041466655},
		{Availability: core.AvailOffline},
		{},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTheDownloadAsksTheScoreBasedRecaptchaAndTakesTheTicketsLink(t *testing.T) {
	s := newSite(t)
	var seen hoster.Captcha
	l, err := NewClient(s.URL, s.Client()).UnlockAsking(context.Background(), "https://mxdrop.click/e/free", "", answering("tok", &seen))
	if err != nil {
		t.Fatal(err)
	}
	if seen.Kind != hoster.Recaptcha || seen.SiteKey != "6LetXaoUAAAAAB6axgg4WLG9oZ_6QLTsFXZj-5sd" || seen.Action != "download" ||
		seen.PageURL != s.URL+"/f/free?download" {
		t.Errorf("asked %+v, want the page's reCAPTCHA with its action", seen)
	}
	if s.form["a"] != "genticket" || s.form["csrf"] != "4cab209669371dcc8a3a3992724504ca" || s.form["token"] != "tok" || s.form["xhr"] != "XMLHttpRequest" {
		t.Errorf("the ticket was asked with %v", s.form)
	}
	want := "https://s-delivery9.mxcontent.net/v/0a1b2c3d.mp4?s=x&e=1&_t=2"
	if l.URL != want || l.Conns != 1 || l.Name != "Sintel.2010.1080p.mp4" || l.Headers["Referer"] != s.URL+"/f/free?download" {
		t.Errorf("Unlock = %+v, want %s over one connection", l, want)
	}
}

func TestATurnstileKeyIsAskedWhenTheScriptRunsNoRecaptcha(t *testing.T) {
	p := downloadPage{cfKey: "0x4AAAAAABnZWBl3For9T9R4"}
	c := p.captcha("function recaptcha(){}", "https://mixdrop.ag/f/x?download")
	if c.Kind != hoster.Turnstile || c.SiteKey != "0x4AAAAAABnZWBl3For9T9R4" || c.Action != "" {
		t.Errorf("captcha = %+v, want the Turnstile", c)
	}
}

func TestARefusedAnswerIsAskedForAgain(t *testing.T) {
	s := newSite(t)
	s.answer = `{"type":"error","msg":"Failed captcha verification. Please try again."}`
	var seen hoster.Captcha
	_, err := NewClient(s.URL, s.Client()).UnlockAsking(context.Background(), "https://mixdrop.ag/f/free", "", answering("tok", &seen))
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonCaptcha || s.tickets.Load() != maxCaptchaTries {
		t.Errorf("Unlock = %v after %d tickets, want a captcha refusal after %d", err, s.tickets.Load(), maxCaptchaTries)
	}
}

func TestAFileTheTicketCannotFindIsGone(t *testing.T) {
	s := newSite(t)
	s.answer = `{"type":"error","msg":"File not found"}`
	var seen hoster.Captcha
	_, err := NewClient(s.URL, s.Client()).UnlockAsking(context.Background(), "https://mixdrop.ag/f/free", "", answering("tok", &seen))
	if !hoster.IsGone(err) {
		t.Errorf("Unlock = %v, want gone", err)
	}
}

func TestWithoutAnyoneToAnswerTheDownloadWaitsForTheCaptcha(t *testing.T) {
	s := newSite(t)
	_, err := NewClient(s.URL, s.Client()).Unlock(context.Background(), "https://mixdrop.ag/f/free", "")
	if !errors.Is(err, hoster.ErrNoAnswer) {
		t.Errorf("Unlock = %v, want no answer", err)
	}
}

func TestAGoneFileIsNotAsked(t *testing.T) {
	s := newSite(t)
	var seen hoster.Captcha
	_, err := NewClient(s.URL, s.Client()).UnlockAsking(context.Background(), "https://mixdrop.ag/f/missing", "", answering("tok", &seen))
	if !hoster.IsGone(err) || seen.Kind != "" {
		t.Errorf("Unlock = %v with %+v asked, want gone without a captcha", err, seen)
	}
}
