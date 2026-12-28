// Package protector opens the pages of the link protectors Filecrypt and
// Keeplinks into the links behind them. A captcha or a folder password on the
// way is put to the person, or to a captcha service they set up, through an
// Asker; nothing on the page is solved or skipped behind their back.
package protector

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// The ways an Open ends without links.
var (
	// ErrHandOver is a page this package cannot read, even from a browser
	// a person brought it up in.
	ErrHandOver = errors.New("protector: the page cannot be read here")
	// ErrNoBrowser is a page only a browser gets through, a browser check,
	// a captcha only the site's own page shows or a layout this package does
	// not know, with no browser to show it in. It wraps what stopped the
	// plain read.
	ErrNoBrowser = errors.New("protector: the page needs a browser, and there is none")
	ErrOffline   = errors.New("protector: the folder is gone")
	ErrPassword  = errors.New("protector: no password opened the folder")
	ErrCaptcha   = errors.New("protector: the captcha was not answered")
	ErrEmpty     = errors.New("protector: the folder holds no links")
)

// Folder is what a protected page opened into.
type Folder struct {
	Title string
	Links []string
	// Password is the folder password that opened it, which uploaders mostly
	// reuse as the archive password.
	Password string
}

// Asker puts what a page asks for to a person or a captcha service. Both
// calls block until there is an answer and fail when the question was
// skipped or nobody answered in time.
type Asker interface {
	Captcha(ctx context.Context, host string, c hoster.Captcha) (string, error)
	// Password asks for the password of the folder title on host. wrong is
	// set once a password was turned down.
	Password(ctx context.Context, host, title string, wrong bool) (string, error)
}

// Opener opens protected pages, one at a time so a site sees no more than
// one visitor's worth of requests from us.
type Opener struct {
	// NewClient returns the client one page is opened with. Each open gets a
	// fresh one, since the sites keep the progress through a folder in
	// cookies.
	NewClient func() *http.Client
	Ask       Asker
	// Passwords lists the passwords the user keeps, tried before anybody is
	// asked. Nil tries none.
	Passwords func() []string
	// OpenDLC reads a DLC container. Nil leaves DLCs alone.
	OpenDLC func(ctx context.Context, data []byte) ([]string, error)
	// Pause is the wait between two requests for single links.
	Pause time.Duration
	// Browse shows a page the plain read did not get through in a browser
	// the person works through by hand, and returns it once ready says it
	// shows the links. Nil fails such a page with ErrNoBrowser.
	Browse Browser

	mu sync.Mutex
}

// New returns an Opener on KnightLoader's own HTTP client.
func New(ask Asker) *Opener {
	return &Opener{NewClient: DefaultClient, Ask: ask, Pause: time.Second}
}

// DefaultClient is a client with a cookie jar of its own that names
// KnightLoader as it is and reports a browser check rather than reading it
// as the page.
func DefaultClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return httpx.New(httpx.Options{Class: httpx.ClassHosters, Jar: jar, RefuseBrowserChecks: true})
}

// Browser brings up raw for a person in a real browser and returns the page
// once ready accepts its markup. done ends the visit.
type Browser func(ctx context.Context, host, raw string, ready func(at *url.URL, html string) bool) (b Browsed, done func(), err error)

// Browsed is a page a person brought up in a browser.
type Browsed struct {
	URL  *url.URL
	HTML string
	// Fetch loads an address from inside that browser, with its cookies.
	Fetch func(ctx context.Context, raw string) ([]byte, error)
}

type site interface {
	match(u *url.URL) bool
	open(ctx context.Context, s *session, u *url.URL, password string) (Folder, error)
	// browse reads the page from the browser the person brought it up in.
	browse(ctx context.Context, s *session, u *url.URL) (Folder, error)
}

var sites = []site{filecrypt{}, keeplinks{}}

func siteFor(raw string) (site, *url.URL) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, nil
	}
	for _, s := range sites {
		if s.match(u) {
			return s, u
		}
	}
	return nil, nil
}

// Match reports whether raw is a page of a protector this package reads.
func Match(raw string) bool {
	s, _ := siteFor(raw)
	return s != nil
}

// Domains are the hosts the protector of raw answers under.
func Domains(raw string) []string {
	host := Host(raw)
	for _, hosts := range []map[string]bool{filecryptHosts, keeplinksHosts} {
		if hosts[host] {
			out := make([]string, 0, len(hosts))
			for h := range hosts {
				out = append(out, h)
			}
			slices.Sort(out)
			return out
		}
	}
	return nil
}

func siteHost(u *url.URL) string {
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// Host is the protector's name for raw, as a person knows it.
func Host(raw string) string {
	_, u := siteFor(raw)
	if u == nil {
		return ""
	}
	return siteHost(u)
}

// Open reads the page raw into its links. password is the one the links came
// with, tried first.
func (o *Opener) Open(ctx context.Context, raw, password string) (Folder, error) {
	s, u := siteFor(raw)
	if s == nil {
		return Folder{}, ErrHandOver
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	hc := *o.NewClient()
	hc.Transport = &strayCookies{next: hc.Transport}
	stay := hc
	stay.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	ses := &session{o: o, hc: &hc, stay: &stay, host: Host(raw)}
	ses.pw = passwords{given: password, ses: ses}
	f, err := s.open(ctx, ses, u, password)
	if errors.Is(err, ErrHandOver) || errors.Is(err, httpx.ErrBrowserCheck) {
		f, err = ses.browse(ctx, s, u, err)
	}
	if err == nil && len(f.Links) == 0 {
		err = ErrEmpty
	}
	return f, err
}

// browse has the person bring the page up in a browser, past whatever
// stopped the plain read.
func (s *session) browse(ctx context.Context, st site, u *url.URL, stopped error) (Folder, error) {
	if s.o.Browse == nil {
		return Folder{}, fmt.Errorf("%w: %w", ErrNoBrowser, stopped)
	}
	f, err := st.browse(ctx, s, u)
	if errors.Is(err, ErrNoBrowser) {
		err = fmt.Errorf("%w: %w", err, stopped)
	}
	return f, err
}

// strayCookies sends the cookies net/http turns down for their names back to
// the host that set them. Keeplinks marks an unlocked folder with
// flag[<id>]=1, and brackets are not allowed in a cookie name, so the jar
// drops it and the folder stays locked.
type strayCookies struct {
	next http.RoundTripper
	mu   sync.Mutex
	kept map[string][]string
}

func (s *strayCookies) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	s.mu.Lock()
	pairs := slices.Clone(s.kept[host])
	s.mu.Unlock()
	if len(pairs) > 0 {
		req = req.Clone(req.Context())
		if c := req.Header.Get("Cookie"); c != "" {
			pairs = append([]string{c}, pairs...)
		}
		req.Header.Set("Cookie", strings.Join(pairs, "; "))
	}
	next := s.next
	if next == nil {
		next = http.DefaultTransport
	}
	resp, err := next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	for _, line := range resp.Header.Values("Set-Cookie") {
		if _, err := http.ParseSetCookie(line); err == nil {
			continue
		}
		pair, _, _ := strings.Cut(line, ";")
		pair = strings.TrimSpace(pair)
		if name, _, ok := strings.Cut(pair, "="); ok && name != "" {
			s.keep(host, name, pair)
		}
	}
	return resp, nil
}

func (s *strayCookies) keep(host, name, pair string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kept == nil {
		s.kept = map[string][]string{}
	}
	pairs := slices.DeleteFunc(s.kept[host], func(p string) bool { return strings.HasPrefix(p, name+"=") })
	s.kept[host] = append(pairs, pair)
}

// session is one open of one page.
type session struct {
	o    *Opener
	hc   *http.Client
	stay *http.Client
	host string
	pw   passwords
}

// maxPage caps what is read of one page. The pages are tens of kilobytes.
const maxPage = 4 << 20

type page struct {
	url    *url.URL
	status int
	body   string
	// location is the redirect a client that stays answered with.
	location string
}

// send makes a request of the page. Protectors are on the internet, so nothing
// a page names may lead into the home network.
func (s *session) send(ctx context.Context, hc *http.Client, req *http.Request) (*http.Response, error) {
	return hc.Do(req.WithContext(httpx.Confine(ctx, httpx.ScopePublic)))
}

func (s *session) do(ctx context.Context, hc *http.Client, req *http.Request) (*page, error) {
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "en")
	resp, err := s.send(ctx, hc, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return nil, err
	}
	return &page{url: resp.Request.URL, status: resp.StatusCode, body: string(b), location: resp.Header.Get("Location")}, nil
}

func (s *session) get(ctx context.Context, raw string) (*page, error) {
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	return s.do(ctx, s.hc, req)
}

// peek fetches raw without following its redirect.
func (s *session) peek(ctx context.Context, raw string) (*page, error) {
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	return s.do(ctx, s.stay, req)
}

// submit sends f, which may hold the user's archive passwords, to the protector
// the page belongs to and to nobody else.
func (s *session) submit(ctx context.Context, base *url.URL, f form, values url.Values) (*page, error) {
	target := *base
	if f.action != "" {
		u, err := base.Parse(f.action)
		if err != nil {
			return nil, err
		}
		target = *u
	}
	if host := siteHost(&target); !filecryptHosts[host] && !keeplinksHosts[host] {
		return nil, fmt.Errorf("%w: the form leads to %s", ErrHandOver, target.Host)
	}
	target.Scheme = "https"
	method, body := http.MethodPost, values.Encode()
	if strings.EqualFold(f.method, http.MethodGet) {
		target.RawQuery = body
		method, body = http.MethodGet, ""
	}
	req, err := http.NewRequest(method, target.String(), strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Referer", base.String())
	return s.do(ctx, s.hc, req)
}

// image fetches a captcha picture.
func (s *session) image(ctx context.Context, base *url.URL, src string) ([]byte, error) {
	u, err := base.Parse(src)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Referer", base.String())
	resp, err := s.send(ctx, s.hc, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: the captcha picture answered %s", ErrHandOver, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxPage))
}

func (s *session) captcha(ctx context.Context, c hoster.Captcha) (string, error) {
	text, err := s.o.Ask.Captcha(ctx, s.host, c)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%w: %w", ErrCaptcha, err)
	}
	return text, nil
}

func (s *session) wait(ctx context.Context) error {
	if s.o.Pause <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(s.o.Pause)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// maxAsks is how often a person is asked for the password of one folder.
const maxAsks = 3

// passwords hands out the folder passwords to try: the one the links came
// with, then the user's own list, then whatever the person types.
type passwords struct {
	given string
	ses   *session
	tried map[string]bool
	queue []string
	asks  int
	title string
}

func (p *passwords) next(ctx context.Context, wrong bool) (string, error) {
	if p.tried == nil {
		p.tried = map[string]bool{}
		p.queue = append(p.queue, p.given)
		if p.ses.o.Passwords != nil {
			p.queue = append(p.queue, p.ses.o.Passwords()...)
		}
	}
	for len(p.queue) > 0 {
		pw := p.queue[0]
		p.queue = p.queue[1:]
		if pw = strings.TrimSpace(pw); pw != "" && !p.tried[pw] {
			p.tried[pw] = true
			return pw, nil
		}
	}
	for p.asks < maxAsks {
		p.asks++
		pw, err := p.ses.o.Ask.Password(ctx, p.ses.host, p.title, wrong || len(p.tried) > 0)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", fmt.Errorf("%w: %w", ErrPassword, err)
		}
		if pw = strings.TrimSpace(pw); pw != "" && !p.tried[pw] {
			p.tried[pw] = true
			return pw, nil
		}
	}
	return "", ErrPassword
}
