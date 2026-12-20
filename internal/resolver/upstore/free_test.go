package upstore

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/upstore/ustest"
)

type freeHarness struct {
	mu       sync.Mutex
	answers  []string
	captchas []hoster.Captcha
	slept    []time.Duration
}

func (h *freeHarness) solve(_ context.Context, _ string, c hoster.Captcha) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.captchas = append(h.captchas, c)
	a := h.answers[0]
	if len(h.answers) > 1 {
		h.answers = h.answers[1:]
	}
	return a, nil
}

func (h *freeHarness) sleep(_ context.Context, d time.Duration) error {
	h.mu.Lock()
	h.slept = append(h.slept, d)
	h.mu.Unlock()
	return nil
}

func (h *freeHarness) total() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	var sum time.Duration
	for _, d := range h.slept {
		sum += d
	}
	return sum
}

func newFreeBackend(srv *ustest.Server, answers ...string) (*FreeBackend, *fakeEngine, *updates, *freeHarness) {
	eng := &fakeEngine{got: make(chan handoff, 4)}
	ups := &updates{}
	h := &freeHarness{answers: answers}
	b := NewFreeBackend(NewClient(srv.URL, srv.Client()), eng, ups.add)
	b.Solve, b.Sleep = h.solve, h.sleep
	return b, eng, ups, h
}

func TestAFreeDownloadAcceptsTheTermsSitsOutTheCountdownAndAnswersTheHCaptcha(t *testing.T) {
	srv := ustest.New(t)
	link := srv.Add(fileID, ustest.File{Name: "talk.mkv", Size: "61.25 MB"})
	b, eng, _, h := newFreeBackend(srv, ustest.Token)

	b.Download("t1", link, nil, 8)
	got := awaitHandoff(t, eng)

	if got.url != srv.Link(fileID) || got.conns != 1 {
		t.Errorf("handed on %s over %d connections, want the answer's link over one", got.url, got.conns)
	}
	if len(h.captchas) != 1 || h.captchas[0].Kind != hoster.HCaptcha || h.captchas[0].SiteKey != ustest.SiteKey ||
		h.captchas[0].PageURL != "https://upstore.net/"+fileID {
		t.Errorf("captchas = %+v, want the countdown page's hCaptcha", h.captchas)
	}
	want := 2*termsPause + ustest.Countdown*tick + time.Second
	if h.total() != want {
		t.Errorf("waited %v, want both steps of the terms and the countdown, %v", h.total(), want)
	}
}

func TestARefusedCaptchaIsAskedAgain(t *testing.T) {
	srv := ustest.New(t)
	link := srv.Add(fileID, ustest.File{Name: "talk.mkv", Size: "61.25 MB"})
	b, eng, _, h := newFreeBackend(srv, "wrong", ustest.Token)

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)
	if len(h.captchas) != 2 {
		t.Errorf("asked %d captchas, want a second after the refusal", len(h.captchas))
	}
}

func TestThePauseBetweenFreeDownloadsIsSatOut(t *testing.T) {
	srv := ustest.New(t)
	srv.PauseFree(1, 25)
	link := srv.Add(fileID, ustest.File{Name: "talk.mkv", Size: "61.25 MB"})
	b, eng, _, h := newFreeBackend(srv, ustest.Token)

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)
	if h.total() < 25*time.Minute || len(h.captchas) != 1 {
		t.Errorf("waited %v with %d captchas, want the 25 minutes sat out before the captcha", h.total(), len(h.captchas))
	}
}

func TestAFreeDownloadThatCannotGoAheadFailsWithItsCause(t *testing.T) {
	for _, c := range []struct {
		name  string
		file  *ustest.File
		daily bool
		want  core.Reason
	}{
		{name: "gone", want: core.ReasonGone},
		{name: "premium only", file: &ustest.File{Name: "a.bin", Size: "3 GB", PremiumOnly: true}, want: core.ReasonAuth},
		{name: "daily limit", file: &ustest.File{Name: "a.bin", Size: "3 MB"}, daily: true, want: core.ReasonLimit},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := ustest.New(t)
			link := "https://upstore.net/" + fileID
			if c.file != nil {
				link = srv.Add(fileID, *c.file)
			}
			if c.daily {
				srv.DailyLimit()
			}
			b, eng, ups, _ := newFreeBackend(srv, ustest.Token)

			b.Download("t1", link, nil, 1)
			if u := awaitSettled(t, ups); u.Reason != c.want {
				t.Errorf("settled as %+v, want %q", u, c.want)
			}
			if len(eng.handoffs()) > 0 {
				t.Error("a failed download reached the engine")
			}
		})
	}
}

func TestTheFreeClientClaimsEveryFileLink(t *testing.T) {
	r := FreeResolver{}
	if !r.Match("https://upsto.re/"+fileID) || r.Match("https://upstore.net/premium") {
		t.Error("the free client claims the wrong links")
	}
	res, err := r.Resolve(context.Background(), resolver.Request{URL: "https://upsto.re/" + fileID})
	if err != nil || res.DirectURL != "https://upstore.net/"+fileID || res.Connections != 1 {
		t.Errorf("Resolve = %+v, %v; want the canonical link over one connection", res, err)
	}
}
