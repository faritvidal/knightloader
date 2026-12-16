// Package browsercheck gets a hoster client's requests past a browser check,
// Cloudflare's or DDoS-Guard's, by sending them from KnightLoader's own
// Chromium once the check stops a plain request.
//
// What the check grants cannot be handed to a plain client: the clearance
// cookie only counts for the browser it was granted to, which Cloudflare
// tells apart by its TLS handshake. So the requests themselves go out from a
// page of the site, once that page is past the check, and the client reads
// their answers as if it had sent them.
package browsercheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/signinbrowser"
	"github.com/junkerderprovinz/knightloader/internal/sitelogin"
)

// SiteID is the sign-in browser's site id for the hosters' window.
const SiteID = "hosters"

// hold is how long a host's requests go through the browser after its check
// stopped a plain one. The check comes and goes with the site's settings, so
// after that a plain request is tried again.
const hold = 30 * time.Minute

// Window is the browser the requests go out from, a signinbrowser.Manager.
type Window interface {
	Available() bool
	OpenSite() string
	Open(ctx context.Context, site sitelogin.Site, width, height int, scale float64) error
	Evaluate(ctx context.Context, siteID, expr string) (json.RawMessage, error)
	Exchange(ctx context.Context, siteID string, req *http.Request) (*http.Response, error)
}

// Transport sends requests through base, and the requests for a host of
// domains through the window once base met the host's browser check. A
// request the browser cannot get through fails with httpx.ErrBrowserCheck,
// as base's would, so the client hands the download on as before. base must
// refuse browser checks (see httpx.Options.RefuseBrowserChecks).
type Transport struct {
	base    http.RoundTripper
	window  Window
	domains []string

	// every is how often the page is looked at while the check runs, and
	// wait how long the check may take.
	every, wait time.Duration
	now         func() time.Time

	// mu keeps one request at a time in the page, which moves between the
	// sites.
	mu      sync.Mutex
	holdsMu sync.Mutex
	holds   map[string]time.Time
}

// New returns a Transport over base whose window may show domains and
// everything below them. A nil window leaves every check standing.
func New(base http.RoundTripper, window Window, domains []string) *Transport {
	return &Transport{
		base: base, window: window, domains: domains,
		every: time.Second, wait: 25 * time.Second, now: time.Now,
		holds: map[string]time.Time{},
	}
}

func (t *Transport) takes(host string) bool {
	host = strings.ToLower(host)
	return slices.ContainsFunc(t.domains, func(d string) bool { return host == d || strings.HasSuffix(host, "."+d) })
}

func (t *Transport) held(host string) bool {
	t.holdsMu.Lock()
	defer t.holdsMu.Unlock()
	return t.now().Before(t.holds[host])
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	if !t.takes(host) || t.window == nil || !t.window.Available() {
		return t.base.RoundTrip(req)
	}
	if !t.held(host) {
		resp, err := t.base.RoundTrip(req)
		if !errors.Is(err, httpx.ErrBrowserCheck) || req.Body != nil && req.GetBody == nil {
			return resp, err
		}
		t.holdsMu.Lock()
		t.holds[host] = t.now().Add(hold)
		t.holdsMu.Unlock()
		if req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			req = req.Clone(req.Context())
			req.Body = body
		}
	}
	resp, err := t.browse(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", httpx.ErrBrowserCheck, err)
	}
	return resp, nil
}

func (t *Transport) browse(req *http.Request) (*http.Response, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	ctx := req.Context()
	origin := req.URL.Scheme + "://" + req.URL.Host
	page := ""
	for try := 0; ; try++ {
		err := t.reach(ctx, origin, page)
		if err == nil {
			var resp *http.Response
			resp, err = t.window.Exchange(ctx, SiteID, req)
			if err == nil && page == "" && req.Method == http.MethodGet && httpx.IsBrowserCheck(resp) {
				// Some sites check a page of their own again, and only a
				// page brought up in the window passes that check.
				resp.Body.Close()
				page = req.URL.String()
				continue
			}
			if err == nil {
				return resp, nil
			}
		}
		// The window closes when it is left alone for a while.
		if !errors.Is(err, signinbrowser.ErrNotOpen) || try > 0 {
			return nil, err
		}
	}
}

// state is how the page in front stands.
type state struct {
	Origin string `json:"origin"`
	Ready  bool   `json:"ready"`
	Check  bool   `json:"check"`
}

// stateScript reads the page in front. A page past Cloudflare's check still
// loads a script from its challenge platform, from another path than the
// check page's.
const stateScript = `({
	origin: location.origin,
	ready: document.readyState === 'complete',
	check: !!window._cf_chl_opt ||
		!!document.querySelector('#challenge-form, #cf-challenge-running, script[src*="/cdn-cgi/challenge-platform/h/"], script[src*="ddos-guard"]') ||
		/^(Just a moment|DDoS-Guard)/i.test(document.title)
})`

// errCheckStands is a check the browser did not get past in time, such as
// one that wants a person to tick a box.
var errCheckStands = errors.New("the site's browser check did not let KnightLoader's browser through")

// reach brings the page in front to origin, or to page there when it is
// set, and waits until it is past the site's check.
func (t *Transport) reach(ctx context.Context, origin, page string) error {
	moved := false
	if page != "" && t.window.OpenSite() == SiteID {
		at, _ := json.Marshal(page)
		if _, err := t.window.Evaluate(ctx, SiteID, "location.assign("+string(at)+")"); err != nil {
			return err
		}
		moved = true
	}
	if t.window.OpenSite() != SiteID {
		site := sitelogin.Hoster(SiteID, "File hosters", strings.TrimPrefix(origin, "https://"), origin+"/", t.domains)
		if err := t.window.Open(ctx, site, 1280, 900, 1); err != nil {
			return err
		}
		moved = true
	}
	deadline := t.now().Add(t.wait)
	for {
		raw, err := t.window.Evaluate(ctx, SiteID, stateScript)
		if errors.Is(err, signinbrowser.ErrNotOpen) {
			return err
		}
		var st state
		if err == nil && json.Unmarshal(raw, &st) == nil {
			switch {
			case st.Origin != origin && !moved:
				at, _ := json.Marshal(origin + "/")
				if _, err := t.window.Evaluate(ctx, SiteID, "location.assign("+string(at)+")"); err != nil {
					return err
				}
				moved = true
			case st.Origin == origin && st.Ready && !st.Check:
				return nil
			}
		}
		if !t.now().Before(deadline) {
			return errCheckStands
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(t.every):
		}
	}
}
