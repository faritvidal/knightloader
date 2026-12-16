package captcha

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeSolver stands in for a paid solving service, so no real API is reached.
type fakeSolver struct {
	calls  atomic.Int32
	text   string
	err    error
	refuse error
	// hold blocks Solve until ctx is done, as a provider still working does.
	hold bool
	seen chan Challenge
}

func (f *fakeSolver) Takes(Challenge) error { return f.refuse }

func (f *fakeSolver) Solve(ctx context.Context, c Challenge) (string, error) {
	f.calls.Add(1)
	if f.seen != nil {
		f.seen <- c
	}
	if f.hold {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return f.text, f.err
}

func solvers(fs ...*fakeSolver) func() []NamedSolver {
	return func() []NamedSolver {
		out := make([]NamedSolver, len(fs))
		for i, f := range fs {
			out[i] = NamedSolver{Label: "solver " + string(rune('A'+i)), Solver: f}
		}
		return out
	}
}

func turnstileRequest() Request {
	return Request{Host: "ddownload.com", TaskID: "t1", Kind: KindWidget, Vendor: VendorTurnstile,
		SiteKey: "0x4AAAA", PageURL: "https://ddownload.com/k3m9x2p7q1ab"}
}

type solved struct {
	text string
	err  error
}

func solveInBackground(ctx context.Context, d *Desk, r Request) chan solved {
	done := make(chan solved, 1)
	go func() {
		text, err := d.Solve(ctx, r)
		done <- solved{text, err}
	}()
	return done
}

func await(t *testing.T, done chan solved) solved {
	t.Helper()
	select {
	case s := <-done:
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("Solve never returned")
		return solved{}
	}
}

func TestTheFirstSolverToAnswerHandsItsTokenBack(t *testing.T) {
	first := &fakeSolver{text: "token-a"}
	second := &fakeSolver{text: "token-b"}
	var settled []Challenge
	d := &Desk{Asks: NewAskSource(), Solvers: solvers(first, second), Solved: func(c Challenge) { settled = append(settled, c) }}

	token, err := d.Solve(context.Background(), turnstileRequest())
	if err != nil || token != "token-a" {
		t.Fatalf("Solve = %q, %v; want the first solver's token", token, err)
	}
	if second.calls.Load() != 0 {
		t.Error("the second solver was asked after the first one answered")
	}
	if len(settled) != 1 || settled[0].TaskID != "t1" || !IsAsked(settled[0].ID) {
		t.Errorf("Solved saw %+v, want the one captcha", settled)
	}
	if len(d.Asks.List()) != 0 {
		t.Error("an answered captcha is still listed")
	}
}

func TestASolverIsHandedTheWidgetAsTheHosterShowsIt(t *testing.T) {
	s := &fakeSolver{text: "token", seen: make(chan Challenge, 1)}
	d := &Desk{Asks: NewAskSource(), Solvers: solvers(s)}

	if _, err := d.Solve(context.Background(), turnstileRequest()); err != nil {
		t.Fatal(err)
	}
	c := <-s.seen
	p, ok := c.Payload.(*WidgetPayload)
	if c.Kind != KindWidget || c.Host != "ddownload.com" || c.TaskID != "t1" || !ok ||
		p.Vendor != VendorTurnstile || p.SiteKey != "0x4AAAA" ||
		p.SiteURL != "https://ddownload.com/k3m9x2p7q1ab" || p.ContextURL != "https://ddownload.com" {
		t.Errorf("the solver got %+v with %+v, want the Turnstile on the file page", c, c.Payload)
	}
}

func TestAScoreBasedRecaptchaReachesTheSolverWithItsAction(t *testing.T) {
	s := &fakeSolver{text: "token", seen: make(chan Challenge, 1)}
	d := &Desk{Asks: NewAskSource(), Solvers: solvers(s)}

	r := Request{Host: "mixdrop.ag", Kind: KindWidget, Vendor: VendorRecaptcha, SiteKey: "6Le", PageURL: "https://mixdrop.ag/f/abc?download", Action: "download"}
	if _, err := d.Solve(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	p, ok := (<-s.seen).Payload.(*WidgetPayload)
	if !ok || p.V3Action != "download" {
		t.Errorf("the solver got %+v, want the action download", p)
	}
}

func TestAPictureReachesThePromptAsADataURL(t *testing.T) {
	d := &Desk{Asks: NewAskSource()}
	done := solveInBackground(context.Background(), d, Request{Host: "h", Kind: KindImage, Image: []byte("\x89PNG\r\n\x1a\n")})

	c := asked(t, d.Asks)
	if p, ok := c.Payload.(*ImagePayload); c.Kind != KindImage || !ok || p.DataURL != "data:image/png;base64,iVBORw0KGgo=" {
		t.Errorf("listed %+v with %+v, want the picture", c, c.Payload)
	}
	d.Asks.Answer(c.ID, "x7k2")
	if s := await(t, done); s.text != "x7k2" || s.err != nil {
		t.Errorf("Solve = %q, %v", s.text, s.err)
	}
}

func TestARefusalPassesTheCaptchaToTheNextSolverInTheUsersOrder(t *testing.T) {
	broke := &fakeSolver{err: &Refusal{Code: "ERROR_ZERO_BALANCE", Detail: "no funds"}}
	next := &fakeSolver{text: "token"}
	d := &Desk{Asks: NewAskSource(), Solvers: solvers(broke, next)}

	token, err := d.Solve(context.Background(), turnstileRequest())
	if err != nil || token != "token" {
		t.Fatalf("Solve = %q, %v; want the second solver's token", token, err)
	}
	if broke.calls.Load() != 1 || next.calls.Load() != 1 {
		t.Errorf("asked %d and %d times, want each once", broke.calls.Load(), next.calls.Load())
	}
}

func TestWithoutASolverThePersonAtThePromptAnswers(t *testing.T) {
	d := &Desk{Asks: NewAskSource()}
	done := solveInBackground(context.Background(), d, turnstileRequest())

	c := asked(t, d.Asks)
	if c.Solver != nil {
		t.Errorf("a captcha no solver was set to work on carries %+v", c.Solver)
	}
	if !d.Asks.Answer(c.ID, "from-the-phone") {
		t.Fatal("the answer was turned away")
	}
	if s := await(t, done); s.text != "from-the-phone" || s.err != nil {
		t.Errorf("Solve = %q, %v; want the person's token", s.text, s.err)
	}
}

func TestAPersonsAnswerStopsTheSolverAtWork(t *testing.T) {
	busy := &fakeSolver{hold: true, seen: make(chan Challenge, 1)}
	d := &Desk{Asks: NewAskSource(), Solvers: solvers(busy)}
	done := solveInBackground(context.Background(), d, turnstileRequest())

	c := <-busy.seen
	if listed := asked(t, d.Asks); listed.Solver == nil || listed.Solver.State != SolverSolving || listed.Solver.Solver != "solver A" {
		t.Errorf("the prompt shows %+v, want solver A at work", listed.Solver)
	}
	d.Asks.Answer(c.ID, "from-the-window")
	if s := await(t, done); s.text != "from-the-window" || s.err != nil {
		t.Errorf("Solve = %q, %v; want the person's token", s.text, s.err)
	}
}

func TestATakenTaskIsNotSentToAnotherSolver(t *testing.T) {
	taken := &fakeSolver{err: errors.Join(ErrTaskTaken, errors.New("timed out"))}
	next := &fakeSolver{text: "token"}
	asks := NewAskSource()
	asks.TTL = 50 * time.Millisecond
	d := &Desk{Asks: asks, Solvers: solvers(taken, next)}

	if _, err := d.Solve(context.Background(), turnstileRequest()); !errors.Is(err, ErrUnanswered) {
		t.Errorf("Solve = %v, want ErrUnanswered", err)
	}
	if next.calls.Load() != 0 {
		t.Error("a captcha a provider may bill went to a second one")
	}
}

func TestACaptchaNobodyAnswersNamesWhyEverySolverDeclined(t *testing.T) {
	broke := &fakeSolver{err: &Refusal{Code: "ERROR_ZERO_BALANCE", Detail: "no funds"}}
	choosy := &fakeSolver{refuse: unsupported("Turnstile")}
	asks := NewAskSource()
	asks.TTL = 50 * time.Millisecond
	d := &Desk{Asks: asks, Solvers: solvers(broke, choosy)}

	_, err := d.Solve(context.Background(), turnstileRequest())
	if !errors.Is(err, ErrUnanswered) {
		t.Fatalf("Solve = %v, want ErrUnanswered", err)
	}
	for _, want := range []string{"solver A", "no funds (ERROR_ZERO_BALANCE)", "solver B", "Turnstile"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Solve failed with %q, which does not say %q", err, want)
		}
	}
	if choosy.calls.Load() != 0 {
		t.Error("a captcha went to a solver that does not take its kind")
	}
}

func TestASkippedCaptchaEndsTheWait(t *testing.T) {
	d := &Desk{Asks: NewAskSource()}
	done := solveInBackground(context.Background(), d, turnstileRequest())

	d.Asks.Abort(asked(t, d.Asks).ID)
	if s := await(t, done); !errors.Is(s.err, ErrSkipped) {
		t.Errorf("Solve = %v, want ErrSkipped", s.err)
	}
}

func TestAStoppedDownloadCallsTheSolverOff(t *testing.T) {
	busy := &fakeSolver{hold: true, seen: make(chan Challenge, 1)}
	d := &Desk{Asks: NewAskSource(), Solvers: solvers(busy)}
	ctx, cancel := context.WithCancel(context.Background())
	done := solveInBackground(ctx, d, turnstileRequest())

	<-busy.seen
	cancel()
	if s := await(t, done); !errors.Is(s.err, context.Canceled) {
		t.Errorf("Solve = %v, want the context's error", s.err)
	}
	if len(d.Asks.List()) != 0 {
		t.Error("the captcha of a stopped download is still listed")
	}
}

func TestASolverStopsWithTheCaptchasTime(t *testing.T) {
	busy := &fakeSolver{hold: true}
	asks := NewAskSource()
	asks.TTL = 50 * time.Millisecond
	d := &Desk{Asks: asks, Solvers: solvers(busy)}

	_, err := d.Solve(context.Background(), turnstileRequest())
	if !errors.Is(err, ErrUnanswered) {
		t.Errorf("Solve = %v, want ErrUnanswered", err)
	}
}

func TestTheSolversWaitForAWatchingPersonAndThenTakeOver(t *testing.T) {
	defer shortenDeskWatch(t)()
	s := &fakeSolver{text: "token"}
	var watched atomic.Bool
	watched.Store(true)
	d := &Desk{Asks: NewAskSource(), Solvers: solvers(s),
		Watched:  func(Challenge) bool { return watched.Load() },
		Patience: func() time.Duration { return time.Minute }}
	done := solveInBackground(context.Background(), d, turnstileRequest())

	c := asked(t, d.Asks)
	if c.Solver == nil || c.Solver.State != SolverWaiting || c.Solver.Until.IsZero() {
		t.Errorf("the prompt shows %+v, want the solvers waiting", c.Solver)
	}
	time.Sleep(20 * time.Millisecond)
	if s.calls.Load() != 0 {
		t.Fatal("a solver started while somebody watched")
	}
	watched.Store(false)
	if r := await(t, done); r.text != "token" || r.err != nil {
		t.Errorf("Solve = %q, %v; want the solver's token once nobody watched", r.text, r.err)
	}
}

func TestAnAnswerWhileTheSolversWaitCostsNothing(t *testing.T) {
	defer shortenDeskWatch(t)()
	s := &fakeSolver{text: "token"}
	d := &Desk{Asks: NewAskSource(), Solvers: solvers(s),
		Watched:  func(Challenge) bool { return true },
		Patience: func() time.Duration { return time.Minute }}
	done := solveInBackground(context.Background(), d, turnstileRequest())

	d.Asks.Answer(asked(t, d.Asks).ID, "from-the-phone")
	if r := await(t, done); r.text != "from-the-phone" {
		t.Errorf("Solve = %q, %v", r.text, r.err)
	}
	time.Sleep(20 * time.Millisecond)
	if s.calls.Load() != 0 {
		t.Error("a solver was paid for a captcha a person answered")
	}
}

func TestEveryReportReachesTheListAndTellsTheApp(t *testing.T) {
	asks := NewAskSource()
	var mu sync.Mutex
	var states []string
	asks.Changed = func() {
		for _, c := range asks.List() {
			if c.Solver != nil {
				mu.Lock()
				states = append(states, c.Solver.State)
				mu.Unlock()
			}
		}
	}
	broke := &fakeSolver{err: &Refusal{Code: "ERROR_ZERO_BALANCE"}}
	asks.TTL = 50 * time.Millisecond
	d := &Desk{Asks: asks, Solvers: solvers(broke)}

	if _, err := d.Solve(context.Background(), turnstileRequest()); !errors.Is(err, ErrUnanswered) {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(states) < 2 || states[0] != SolverSolving || states[len(states)-1] != SolverStopped {
		t.Errorf("the list showed %v, want solving and then stopped", states)
	}
}

func TestSolverTakeoverIsNeverPastHalfTheCaptchasTime(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		expires time.Time
		want    time.Time
	}{
		{"no deadline", time.Time{}, now.Add(time.Minute)},
		{"a long deadline", now.Add(10 * time.Minute), now.Add(time.Minute)},
		{"a short deadline", now.Add(time.Minute), now.Add(30 * time.Second)},
	}
	for _, c := range cases {
		if got := TakeoverAt(now, time.Minute, c.expires); !got.Equal(c.want) {
			t.Errorf("%s: takeover at %v, want %v", c.name, got, c.want)
		}
	}
}

func shortenDeskWatch(t *testing.T) func() {
	t.Helper()
	was := deskWatchInterval
	deskWatchInterval = time.Millisecond
	return func() { deskWatchInterval = was }
}
