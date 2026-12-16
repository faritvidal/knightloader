package browsercheck

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/signinbrowser"
	"github.com/junkerderprovinz/knightloader/internal/sitelogin"
)

// plain stands in for the client's own transport: the hosts in checked
// answer with the browser check.
type plain struct {
	mu      sync.Mutex
	checked map[string]bool
	sent    []string
}

func (p *plain) RoundTrip(req *http.Request) (*http.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, req.URL.String())
	if p.checked[req.URL.Hostname()] {
		return nil, httpx.ErrBrowserCheck
	}
	return answer(200, "plain"), nil
}

func answer(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

// window stands in for the sign-in browser. pages lists the states the page
// in front goes through, the last of which it stays in.
type window struct {
	mu        sync.Mutex
	none      bool
	open      string
	opened    []sitelogin.Site
	at        string
	states    []state
	navigated []string
	exchanged []string
	bodies    []string
	// guarded pages answer an exchange with the check until the window was
	// navigated to them.
	guarded map[string]bool
	// lands is where a page the window navigates to ends up, the page
	// itself when empty.
	lands string
}

func (w *window) Available() bool { return !w.none }

func (w *window) OpenSite() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.open
}

func (w *window) Open(_ context.Context, site sitelogin.Site, _, _ int, _ float64) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.open = site.ID
	w.opened = append(w.opened, site)
	w.at = strings.TrimSuffix(site.LoginURL, "/")
	return nil
}

func (w *window) Evaluate(_ context.Context, siteID, expr string) (json.RawMessage, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if siteID != w.open {
		return nil, signinbrowser.ErrNotOpen
	}
	if to, ok := strings.CutPrefix(expr, "location.assign("); ok {
		var u string
		_ = json.Unmarshal([]byte(strings.TrimSuffix(to, ")")), &u)
		w.navigated = append(w.navigated, u)
		if at, err := url.Parse(u); err == nil {
			w.at = at.Scheme + "://" + at.Host
		}
		return json.RawMessage("null"), nil
	}
	if expr == pageScript {
		shown := w.navigated[len(w.navigated)-1]
		if w.lands != "" {
			shown = w.lands
		}
		return json.Marshal(map[string]string{"url": shown, "html": "<html>shown at " + shown + "</html>"})
	}
	st := state{Origin: w.at, Ready: true}
	if len(w.states) > 0 {
		st = w.states[0]
		if st.Origin == "" {
			st.Origin = w.at
		}
		if len(w.states) > 1 {
			w.states = w.states[1:]
		}
	}
	return json.Marshal(st)
}

func (w *window) Exchange(_ context.Context, siteID string, req *http.Request) (*http.Response, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if siteID != w.open {
		return nil, signinbrowser.ErrNotOpen
	}
	w.exchanged = append(w.exchanged, req.URL.String())
	if w.guarded[req.URL.String()] && !slices.Contains(w.navigated, req.URL.String()) {
		resp := answer(http.StatusForbidden, "<script>window._cf_chl_opt = {}</script>")
		resp.Header.Set("Cf-Mitigated", "challenge")
		return resp, nil
	}
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		w.bodies = append(w.bodies, string(b))
	}
	return answer(200, "browser"), nil
}

func newTransport(p *plain, w Window) *Transport {
	t := New(p, w, []string{"files.example", "other.example"})
	t.every = time.Millisecond
	t.wait = 50 * time.Millisecond
	return t
}

func get(t *testing.T, rt http.RoundTripper, rawurl string) (string, error) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, rawurl, nil)
	resp, err := rt.RoundTrip(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b), nil
}

func TestAHostThatAnswersGoesOnWithoutTheBrowser(t *testing.T) {
	p, w := &plain{}, &window{}
	if got, err := get(t, newTransport(p, w), "https://files.example/abc"); err != nil || got != "plain" {
		t.Errorf("got %q, %v", got, err)
	}
	if len(w.opened) != 0 {
		t.Error("the browser was opened for a host that answered")
	}
}

func TestACheckSendsTheHostsRequestsThroughTheBrowser(t *testing.T) {
	p, w := &plain{checked: map[string]bool{"files.example": true}}, &window{}
	tr := newTransport(p, w)
	for _, link := range []string{"https://files.example/abc", "https://files.example/def"} {
		if got, err := get(t, tr, link); err != nil || got != "browser" {
			t.Fatalf("%s: got %q, %v", link, got, err)
		}
	}
	if len(p.sent) != 1 {
		t.Errorf("plain requests %v, want the first alone", p.sent)
	}
	if len(w.opened) != 1 || w.opened[0].LoginURL != "https://files.example/" || w.opened[0].ID != SiteID {
		t.Errorf("opened %v, want one window on the site", w.opened)
	}
	if !w.opened[0].Owns("dl.other.example") {
		t.Error("the window may not show the other hosters' pages")
	}
	if len(w.exchanged) != 2 {
		t.Errorf("exchanged %v", w.exchanged)
	}
}

func TestAHostOffTheListKeepsItsCheck(t *testing.T) {
	p, w := &plain{checked: map[string]bool{"elsewhere.example": true}}, &window{}
	if _, err := get(t, newTransport(p, w), "https://elsewhere.example/x"); !errors.Is(err, httpx.ErrBrowserCheck) {
		t.Errorf("err = %v, want the check", err)
	}
	if len(w.opened) != 0 {
		t.Error("the browser was opened for a host off the list")
	}
}

func TestWithoutABrowserTheCheckStands(t *testing.T) {
	p := &plain{checked: map[string]bool{"files.example": true}}
	for _, w := range []Window{nil, &window{none: true}} {
		if _, err := get(t, newTransport(p, w), "https://files.example/abc"); !errors.Is(err, httpx.ErrBrowserCheck) {
			t.Errorf("err = %v, want the check", err)
		}
	}
}

func TestAFormIsSentAgainFromTheBrowser(t *testing.T) {
	p, w := &plain{checked: map[string]bool{"files.example": true}}, &window{}
	req, _ := http.NewRequest(http.MethodPost, "https://files.example/abc", strings.NewReader("op=download2"))
	resp, err := newTransport(p, w).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(w.bodies) != 1 || w.bodies[0] != "op=download2" {
		t.Errorf("the browser sent %v", w.bodies)
	}
}

func TestThePageMovesToTheRequestsSiteAndSitsOutItsCheck(t *testing.T) {
	p := &plain{checked: map[string]bool{"files.example": true, "other.example": true}}
	w := &window{}
	tr := newTransport(p, w)
	if _, err := get(t, tr, "https://files.example/abc"); err != nil {
		t.Fatal(err)
	}
	w.states = []state{{Check: true}, {Ready: false}, {Ready: true}}
	if got, err := get(t, tr, "https://other.example/x"); err != nil || got != "browser" {
		t.Fatalf("got %q, %v", got, err)
	}
	if len(w.navigated) != 1 || w.navigated[0] != "https://other.example/" {
		t.Errorf("navigated %v", w.navigated)
	}
	if len(w.states) != 1 {
		t.Errorf("the request went out before the check was through: %v left", w.states)
	}
}

func TestACheckThatStaysFailsAsTheCheck(t *testing.T) {
	p, w := &plain{checked: map[string]bool{"files.example": true}}, &window{states: []state{{Ready: true, Check: true}}}
	if _, err := get(t, newTransport(p, w), "https://files.example/abc"); !errors.Is(err, httpx.ErrBrowserCheck) {
		t.Errorf("err = %v, want the check", err)
	}
	if len(w.exchanged) != 0 {
		t.Error("a request went out from the check page")
	}
}

func TestAClosedWindowIsOpenedAgain(t *testing.T) {
	p, w := &plain{checked: map[string]bool{"files.example": true}}, &window{}
	tr := newTransport(p, w)
	if _, err := get(t, tr, "https://files.example/abc"); err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	w.open = ""
	w.mu.Unlock()
	if got, err := get(t, tr, "https://files.example/def"); err != nil || got != "browser" {
		t.Errorf("got %q, %v", got, err)
	}
	if len(w.opened) != 2 {
		t.Errorf("opened %d windows, want a second one", len(w.opened))
	}
}

func TestTheHostIsTriedPlainAgainOnceTheHoldEnds(t *testing.T) {
	p, w := &plain{checked: map[string]bool{"files.example": true}}, &window{}
	tr := newTransport(p, w)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return now }
	if _, err := get(t, tr, "https://files.example/abc"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(hold + time.Minute)
	p.checked = nil
	if got, err := get(t, tr, "https://files.example/abc"); err != nil || got != "plain" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestAPageWhoseCheckStopsTheBrowsersRequestIsReadFromTheWindow(t *testing.T) {
	p := &plain{checked: map[string]bool{"files.example": true}}
	w := &window{guarded: map[string]bool{"https://files.example/abc": true}}
	req, _ := http.NewRequest(http.MethodGet, "https://files.example/abc", nil)
	resp, err := newTransport(p, w).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), "<html>shown at https://files.example/abc</html>") {
		t.Errorf("answer = %d %q, want the page the window shows", resp.StatusCode, b)
	}
	if !slices.Contains(w.navigated, "https://files.example/abc") || len(w.exchanged) != 1 {
		t.Errorf("navigated %v, exchanged %v; want the page brought up in the window", w.navigated, w.exchanged)
	}
}

func TestAPageTheWindowLandsElsewhereOnComesBackAsARedirect(t *testing.T) {
	p := &plain{checked: map[string]bool{"files.example": true}}
	w := &window{guarded: map[string]bool{"https://files.example/abc": true}, lands: "https://files.example/abc/name.zip"}
	req, _ := http.NewRequest(http.MethodGet, "https://files.example/abc", nil)
	resp, err := newTransport(p, w).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != w.lands {
		t.Errorf("answer = %d to %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}
