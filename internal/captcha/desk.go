package captcha

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Request is a captcha one of KnightLoader's own hoster clients met on a page.
type Request struct {
	// Host is the hoster asking. TaskID is the download waiting on the
	// answer, "" for none such as a sign-in.
	Host   string
	TaskID string
	// Kind is KindWidget, KindImage or KindClick.
	Kind Kind
	// Vendor is a widget's maker, one of the Vendor constants.
	Vendor  string
	SiteKey string
	// PageURL is the page the widget sits on, which its token is solved for.
	PageURL string
	// Action is what a score-based reCAPTCHA hands to execute, "" for a
	// widget that shows a box.
	Action string
	// Image is the picture of an image or click captcha.
	Image []byte
}

func (r Request) challenge() Challenge {
	c := Challenge{Host: r.Host, TaskID: r.TaskID, Kind: r.Kind}
	if r.Kind == KindImage || r.Kind == KindClick {
		c.Payload = &ImagePayload{DataURL: "data:" + http.DetectContentType(r.Image) + ";base64," + base64.StdEncoding.EncodeToString(r.Image)}
		return c
	}
	origin := r.PageURL
	if u, err := url.Parse(r.PageURL); err == nil {
		origin = u.Scheme + "://" + u.Host
	}
	c.Payload = &WidgetPayload{Vendor: r.Vendor, SiteKey: r.SiteKey, SiteURL: r.PageURL, ContextURL: origin, V3Action: r.Action}
	return c
}

// NamedSolver is a paid solver and the catalogue label its report lines carry.
type NamedSolver struct {
	Label string
	Solver
}

// deskWatchInterval is how often solvers held back for a watching person look
// again. A var so the tests can shorten it.
var deskWatchInterval = time.Second

// Desk answers the captchas KnightLoader's own hoster clients meet. A captcha
// goes to the prompts at once and to the paid solvers in the user's order at
// the same time, and the first answer wins. Its deadline is Asks.TTL.
type Desk struct {
	// Asks lists every captcha for the prompts while it waits.
	Asks *AskSource
	// Solvers returns the paid solvers in the order they are tried. It is
	// read for every captcha, so a key added meanwhile counts. Nil is none.
	Solvers func() []NamedSolver
	// Watched reports whether somebody who could answer c is watching the
	// prompts, and Patience how long the solvers then wait for that person,
	// 0 for not at all. Either nil holds nothing back.
	Watched  func(c Challenge) bool
	Patience func() time.Duration
	// Solved is called once a solver's answer went to the client, so the
	// app can close the prompt as solved. Nil calls nothing.
	Solved func(c Challenge)
}

// Solve returns the answer to r: a token for a widget, the text for an image
// and the point for a click. It fails with ErrSkipped when the person skips
// it, ErrUnanswered when its time runs out, which then names why every solver
// declined, and ctx's error when the download stops. A solver at work is
// called off in every case.
func (d *Desk) Solve(ctx context.Context, r Request) (string, error) {
	a := d.Asks.open(r.challenge())
	defer d.Asks.close(a)

	walkCtx, stop := context.WithDeadline(ctx, a.c.ExpiresAt)
	walked := make(chan walkEnd, 1)
	go func() { walked <- d.walk(walkCtx, a) }()

	text, err := d.Asks.wait(ctx, a)
	stop()
	end := <-walked
	if end.answered && d.Solved != nil {
		d.Solved(a.c)
	}
	if errors.Is(err, ErrUnanswered) && len(end.refusals) > 0 {
		err = fmt.Errorf("%w; %s", err, declined(end.refusals))
	}
	return text, err
}

type walkEnd struct {
	refusals []SolverRefusal
	// answered is set when a solver's answer reached the client.
	answered bool
}

// walk hands a's captcha to the solvers in turn until one answers. A refusal
// passes it on, since no task exists yet; a provider that may hold the task
// ends the walk, since it may bill for it whatever comes back.
func (d *Desk) walk(ctx context.Context, a *ask) walkEnd {
	var all []NamedSolver
	if d.Solvers != nil {
		all = d.Solvers()
	}
	if len(all) == 0 || !Solvable(a.c) {
		return walkEnd{}
	}
	var report SolverReport
	var willing []NamedSolver
	for _, s := range all {
		if err := s.Takes(a.c); err != nil {
			report.Refusals = append(report.Refusals, RefusalFor(s.Label, err))
			continue
		}
		willing = append(willing, s)
	}
	if len(willing) > 0 && !d.hold(ctx, a, report) {
		return walkEnd{refusals: report.Refusals}
	}
	for _, s := range willing {
		if !d.Asks.waiting(a) {
			return walkEnd{refusals: report.Refusals}
		}
		report.State, report.Solver = SolverSolving, s.Label
		d.Asks.report(a, report)
		text, err := s.Solve(ctx, a.c)
		if err == nil {
			return walkEnd{refusals: report.Refusals, answered: d.Asks.Answer(a.c.ID, text)}
		}
		if ctx.Err() != nil {
			return walkEnd{refusals: report.Refusals}
		}
		report.Refusals = append(report.Refusals, RefusalFor(s.Label, err))
		if errors.Is(err, ErrTaskTaken) {
			break
		}
	}
	report.State, report.Solver = SolverStopped, ""
	d.Asks.report(a, report)
	return walkEnd{refusals: report.Refusals}
}

// hold keeps the solvers back while somebody who could answer is watching,
// for no longer than Patience. It returns false once the captcha needs no
// solver any more.
func (d *Desk) hold(ctx context.Context, a *ask, report SolverReport) bool {
	if d.Watched == nil || d.Patience == nil {
		return true
	}
	wait := d.Patience()
	if wait <= 0 || !d.Watched(a.c) {
		return true
	}
	until := TakeoverAt(d.Asks.now(), wait, a.c.ExpiresAt)
	report.State, report.Until = SolverWaiting, until
	d.Asks.report(a, report)

	tick := time.NewTicker(deskWatchInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
		}
		if !d.Asks.waiting(a) {
			return false
		}
		if d.Patience() <= 0 || !d.Watched(a.c) || !d.Asks.now().Before(until) {
			return true
		}
	}
}

// TakeoverAt is when solvers held back for a watching person take over: wait
// after now, and never later than halfway to the captcha's own deadline, so a
// solver still has time to deliver.
func TakeoverAt(now time.Time, wait time.Duration, expires time.Time) time.Time {
	at := now.Add(wait)
	if !expires.IsZero() {
		if half := now.Add(expires.Sub(now) / 2); half.Before(at) {
			at = half
		}
	}
	return at
}

// Solvable reports whether c carries what a paid solver works from: an image
// it can read, or a widget's site key.
func Solvable(c Challenge) bool {
	switch p := c.Payload.(type) {
	case *ImagePayload:
		return p != nil && ImageReadable(p.DataURL) && (c.Kind == KindImage || c.Kind == KindClick)
	case *WidgetPayload:
		return p != nil && p.SiteKey != "" && c.Kind == KindWidget
	}
	return false
}

// declined writes the refusals as a person reads them in a task's error.
func declined(refusals []SolverRefusal) string {
	parts := make([]string, len(refusals))
	for i, r := range refusals {
		why := r.Code
		if r.Detail != "" {
			why = r.Detail + " (" + r.Code + ")"
		}
		parts[i] = r.Solver + " declined: " + why
	}
	return strings.Join(parts, ", ")
}
