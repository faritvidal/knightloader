package vikingfile

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/vikingfile/vftest"
)

func TestFileLinksAreClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://vikingfile.com/f/Qe4xT7bLmW":                 "https://vikingfile.com/f/Qe4xT7bLmW",
		"http://www.vikingfile.com/f/Qe4xT7bLmW":              "https://vikingfile.com/f/Qe4xT7bLmW",
		"https://vikingfile.com/f/Qe4xT7bLmW/":                "https://vikingfile.com/f/Qe4xT7bLmW",
		"https://vikingfile.com/f/Qe4xT7bLmW/holiday.mkv":     "https://vikingfile.com/f/Qe4xT7bLmW",
		"https://vikingfile.com/f/Qe4xT7bLmW?utm_source=post": "https://vikingfile.com/f/Qe4xT7bLmW",
	} {
		got, ok := Normalize(raw)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{
		"https://vikingfile.com/",
		"https://vikingfile.com/f/short",
		"https://vikingfile.com/d/Qe4xT7bLmW/",
		"https://vikingfile.com/f/Qe4x-7bLmW",
		"https://vikingfile.com/public-upload/Qe4xT7bLmW",
		"https://vik1ngf1le.online/f/Qe4xT7bLmW",
		"https://example.com/f/Qe4xT7bLmW",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestResolvingAsksNothing(t *testing.T) {
	res, err := Resolver{}.Resolve(context.Background(), resolver.Request{URL: "http://www.vikingfile.com/f/Qe4xT7bLmW/a.rar"})
	if err != nil || res.DirectURL != "https://vikingfile.com/f/Qe4xT7bLmW" || res.Connections != maxConns {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
}

func TestTheAPINamesSizesAndChecksEveryFileInOneCall(t *testing.T) {
	srv := vftest.New(t)
	live := srv.Add("Qe4xT7bLmW", vftest.File{Name: "Lighthouse Keeper.rar", Body: make([]byte, 4096)})
	r := Resolver{Client: NewClient(srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{live, "https://vikingfile.com/f/Zz9yX8wV7u", "https://example.com/x", live})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Lighthouse Keeper.rar", Size: 4096},
		{Availability: core.AvailOffline},
		{},
		{Availability: core.AvailOnline, Name: "Lighthouse Keeper.rar", Size: 4096},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if checks := srv.Checks(); len(checks) != 1 || !slices.Equal(checks[0], []string{"Qe4xT7bLmW", "Zz9yX8wV7u"}) {
		t.Errorf("checks = %v, want both hashes in one call", checks)
	}
}

func TestALongPasteIsCheckedAHundredAtATime(t *testing.T) {
	srv := vftest.New(t)
	var urls []string
	for i := range 150 {
		urls = append(urls, fmt.Sprintf("https://vikingfile.com/f/a%09d", i))
	}
	Resolver{Client: NewClient(srv.URL, srv.Client())}.Inspect(context.Background(), urls)
	checks := srv.Checks()
	if len(checks) != 2 || len(checks[0]) != maxBatch || len(checks[1]) != 50 {
		t.Errorf("checked in %d calls, want 100 and 50", len(checks))
	}
}

func TestSizesAreReadInBinaryUnits(t *testing.T) {
	for in, want := range map[string]int64{"152.56 MB": 159970755, "1.39 GB": 1492501135, "512 B": 512, "12 KB": 12288, "big": 0} {
		if got := parseSize(in); got != want {
			t.Errorf("parseSize(%q) = %d, want %d", in, got, want)
		}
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

func TestTheTurnstileAnswerGoesToTheMirrorPageAndBringsTheLink(t *testing.T) {
	srv := vftest.New(t)
	link := srv.Add("Qe4xT7bLmW", vftest.File{Name: "Lighthouse Keeper.rar", Body: make([]byte, 3<<20)})
	var asked []hoster.Captcha

	l, err := NewClient(srv.URL, srv.Client()).UnlockAsking(context.Background(), link, "", answering(vftest.Token, &asked))
	if err != nil {
		t.Fatal(err)
	}
	page := srv.URL + vftest.MirrorPath + "Qe4xT7bLmW"
	if l.URL != srv.URL+"/download/Qe4xT7bLmW/Lighthouse%20Keeper.rar" || l.Conns != 1 || l.Name != "Lighthouse Keeper.rar" || l.Size != 3<<20 {
		t.Errorf("link = %+v", l)
	}
	if l.Headers["Referer"] != page || l.Headers["Cookie"] != "PHPSESSID=s-Qe4xT7bLmW" {
		t.Errorf("headers = %v, want the page as referer and its session", l.Headers)
	}
	if len(asked) != 1 || asked[0].Kind != hoster.Turnstile || asked[0].SiteKey != vftest.SiteKey || asked[0].PageURL != page {
		t.Errorf("asked %+v, want the widget of the page the link was sent to", asked)
	}
	if posts := srv.Posts(); len(posts) != 1 || posts[0].Answer != vftest.Token || posts[0].Referer != page {
		t.Errorf("posts = %+v, want the answer posted back to the page", posts)
	}
}

func TestARefusedAnswerIsAskedAgainBeforeTheDownloadFailsAsACaptchaOne(t *testing.T) {
	srv := vftest.New(t)
	link := srv.Add("Qe4xT7bLmW", vftest.File{Name: "a.rar", Body: []byte("rar")})
	var asked []hoster.Captcha

	_, err := NewClient(srv.URL, srv.Client()).UnlockAsking(context.Background(), link, "", answering("wrong", &asked))
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonCaptcha {
		t.Errorf("err = %v, want a captcha refusal", err)
	}
	if len(asked) != maxCaptchaTries {
		t.Errorf("asked %d times, want %d", len(asked), maxCaptchaTries)
	}
}

func TestACaptchaNobodyAnswersStopsTheUnlock(t *testing.T) {
	srv := vftest.New(t)
	link := srv.Add("Qe4xT7bLmW", vftest.File{Name: "a.rar", Body: []byte("rar")})
	_, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), link, "")
	if !errors.Is(err, hoster.ErrNoAnswer) || len(srv.Posts()) != 0 {
		t.Errorf("err = %v after %d posts, want no answer and nothing posted", err, len(srv.Posts()))
	}
}

func TestAPageWithoutAWidgetIsPostedWithoutAnAnswer(t *testing.T) {
	srv := vftest.New(t)
	link := srv.Add("Qe4xT7bLmW", vftest.File{Name: "a.rar", Body: []byte("rar"), NoCaptcha: true})
	var asked []hoster.Captcha
	l, err := NewClient(srv.URL, srv.Client()).UnlockAsking(context.Background(), link, "", answering(vftest.Token, &asked))
	if err != nil || !strings.HasPrefix(l.URL, srv.URL+"/download/") || len(asked) != 0 {
		t.Errorf("link %+v, err %v after %d captchas, want the link without one", l, err, len(asked))
	}
}

func TestAGoneFileIsGone(t *testing.T) {
	for _, status := range []int{404, 200} {
		srv := vftest.New(t)
		srv.GoneStatus = status
		_, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://vikingfile.com/f/Zz9yX8wV7u", "")
		if !hoster.IsGone(err) {
			t.Errorf("err = %v for a gone page answered %d, want gone", err, status)
		}
	}
}

func TestAnotherRefusalIsAWaitWithVikingFilesWords(t *testing.T) {
	srv := vftest.New(t)
	link := srv.Add("Qe4xT7bLmW", vftest.File{Name: "a.rar", Body: []byte("rar"), Refuse: "server unavailable"})
	var asked []hoster.Captcha
	_, err := NewClient(srv.URL, srv.Client()).UnlockAsking(context.Background(), link, "", answering(vftest.Token, &asked))
	var w *hoster.WaitError
	if !errors.As(err, &w) || w.Wait != refusedWait || w.Reason != core.ReasonUnavailable || !strings.Contains(w.Why, "server unavailable") {
		t.Errorf("err = %v, want a wait naming the site's words", err)
	}
}

func TestTheBackendDownloadsAVikingFileLinkThroughTheCaptchaOnOneConnection(t *testing.T) {
	srv := vftest.New(t)
	link := srv.Add("Qe4xT7bLmW", vftest.File{Name: "a.rar", Body: []byte("rar")})
	got := make(chan handoff, 1)
	b := hoster.NewBackend("VikingFile", NewClient(srv.URL, srv.Client()), engine{got}, func(string, core.Update) {})
	b.Solve = func(context.Context, string, hoster.Captcha) (string, error) { return vftest.Token, nil }

	b.Download("t1", link, nil, 4)
	select {
	case h := <-got:
		if !strings.HasPrefix(h.url, srv.URL+"/download/") || h.conns != 1 {
			t.Errorf("handed on %+v, want the link on one connection", h)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was handed on")
	}
}

type handoff struct {
	url   string
	conns int
}

type engine struct{ got chan handoff }

func (e engine) HandoverHeaders(_, url string, _ map[string]string, conns int, _ func(context.Context) (string, map[string]string, error)) {
	e.got <- handoff{url, conns}
}
func (engine) Pause(string)        {}
func (engine) Resume(string)       {}
func (engine) Remove(string, bool) {}
