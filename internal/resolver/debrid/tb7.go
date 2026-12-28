package debrid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// tb7Site is one of the multihosters on the tb7 panel. tb7.pl, xt7.pl and
// gb7.pl serve the same pages and differ only in their plans.
type tb7Site struct {
	id, label, base string
}

var (
	tb7Pl = tb7Site{"tb7", "tb7.pl", "https://tb7.pl"}
	xt7Pl = tb7Site{"xt7", "xt7.pl", "https://xt7.pl"}
	gb7Pl = tb7Site{"gb7", "gb7.pl", "https://gb7.pl"}
)

// Tb7 drives the website of the tb7 panel, which has no API. The pages, the
// form fields and the texts matched follow JDownloader's Tb7AndXt7PlCORE.java
// (revision 48647). The login form carries an invisible reCAPTCHA, but the
// site lets a program in without the token when the password is right.
type Tb7 struct {
	site tb7Site
	user string
	pass string
	base string
	hc   *http.Client

	// mu is held across a login and guards loggedIn, so parallel unlocks
	// share one.
	mu       loginLock
	loggedIn bool
	// form is held from the first step of a download to its second, which does
	// not name the link again.
	form loginLock
}

func NewTb7(user, pass string) *Tb7 { return newTb7(tb7Pl, user, pass) }
func NewXt7(user, pass string) *Tb7 { return newTb7(xt7Pl, user, pass) }
func NewGb7(user, pass string) *Tb7 { return newTb7(gb7Pl, user, pass) }

func newTb7(site tb7Site, user, pass string) *Tb7 {
	// The session cookie is the login, so every client keeps its own jar.
	jar, _ := cookiejar.New(nil)
	hc := httpx.New(httpx.Options{Class: httpx.ClassDebrid, Internet: true, Timeout: 90 * time.Second})
	hc.Jar = jar
	return &Tb7{site: site, user: user, pass: pass, base: site.base, hc: hc, mu: newLoginLock(), form: newLoginLock()}
}

func (t *Tb7) ID() string    { return t.site.id }
func (t *Tb7) Label() string { return t.site.label }

var (
	tb7Expiry       = regexp.MustCompile(`(\d{2})\.(\d{2})\.(\d{4})\s*/\s*(\d{2}):(\d{2})`)
	tb7Left         = regexp.MustCompile(`(?:Pozostały Limit Premium do wykorzystania|Pozostały limit na serwisy dodatkowe)\s*:\s*<b>([^<]+)</b></div>`)
	tb7Unlimited    = regexp.MustCompile(`<br />[^<]*:\s*<b>\s*Bez limitu\s*</b> \|`)
	tb7DownloadLink = regexp.MustCompile(`<a[^>]*href="([^"]+)"[^>]*>\s*Pobierz\s*</a>`)
	tb7LimitShort   = regexp.MustCompile(`Wymagane dodatkowe ([0-9.]+ MB) limitu`)
)

// page fetches path, with form as a POST body when it is not nil, and
// returns the body and the address the redirects ended on. Errors leave the
// URL out, since a form may carry the password.
func (t *Tb7) page(ctx context.Context, path string, form url.Values) (string, *url.URL, error) {
	method, body := http.MethodGet, io.Reader(nil)
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, t.base+path, body)
	if err != nil {
		return "", nil, fmt.Errorf("%s %s: %w", t.site.id, path, httpx.StripURL(err))
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := t.hc.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("%s %s: %w", t.site.id, path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", nil, fmt.Errorf("%s %s: %w", t.site.id, path, err)
	}
	if resp.StatusCode >= 400 {
		return "", nil, fmt.Errorf("%s %s: %s", t.site.id, path, resp.Status)
	}
	return string(raw), resp.Request.URL, nil
}

func tb7SignedIn(html string) bool { return strings.Contains(html, `href="/?wyloguj`) }

// loginLocked posts the login form. t.mu must be held.
func (t *Tb7) loginLocked(ctx context.Context) error {
	t.loggedIn = false
	if t.user == "" || t.pass == "" {
		return fmt.Errorf("%s: a username and a password are required", t.site.id)
	}
	// The form page hands out the session cookie the post is checked against.
	if _, _, err := t.page(ctx, "/login", nil); err != nil {
		return err
	}
	html, _, err := t.page(ctx, "/login", url.Values{"login": {t.user}, "password": {t.pass}})
	if err != nil {
		return err
	}
	if !tb7SignedIn(html) {
		// A program's login with a wrong password is answered as a failed
		// reCAPTCHA check, so both read as a refused login.
		return fmt.Errorf("%s /login: the username or password was refused", t.site.id)
	}
	t.loggedIn = true
	return nil
}

// signedIn logs in unless a session is open. fresh logs in regardless, for a
// session a page came back without.
func (t *Tb7) signedIn(ctx context.Context, fresh bool) error {
	if err := t.mu.lock(ctx); err != nil {
		return err
	}
	defer t.mu.unlock()
	if t.loggedIn && !fresh {
		return nil
	}
	return t.loginLocked(ctx)
}

// Authenticate logs in afresh, for the credential check.
func (t *Tb7) Authenticate(ctx context.Context) error {
	return t.signedIn(ctx, true)
}

// panel fetches a page that needs the session, logging in again once when it
// comes back without one. A redirect to one of the panel's error pages is
// its answer, whatever the page around it shows.
func (t *Tb7) panel(ctx context.Context, path string, form url.Values) (string, error) {
	if err := t.signedIn(ctx, false); err != nil {
		return "", err
	}
	for fresh := false; ; fresh = true {
		html, at, err := t.page(ctx, path, form)
		if err != nil {
			return "", err
		}
		if err := t.refusal(path, html, at); err != nil {
			return "", err
		}
		if tb7SignedIn(html) {
			return html, nil
		}
		if fresh {
			return "", fmt.Errorf("%s %s: the page came back without the session after a fresh login", t.site.id, path)
		}
		if err := t.signedIn(ctx, true); err != nil {
			return "", err
		}
	}
}

// Hosts reads /jdhostingi.txt, one domain per line, which the site keeps for
// download managers and serves without a login.
func (t *Tb7) Hosts(ctx context.Context) (map[string]bool, error) {
	text, _, err := t.page(ctx, "/jdhostingi.txt", nil)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for line := range strings.Lines(text) {
		if d := NormalizeHost(strings.ToLower(line)); strings.Contains(d, ".") && !strings.ContainsAny(d, " <>") {
			set[d] = true
		}
	}
	if len(set) == 0 {
		return nil, fmt.Errorf("%s /jdhostingi.txt: named no hosts", t.site.id)
	}
	return set, nil
}

// Unlock fills the download form in two steps: the first takes the link, the
// second confirms it and answers with the direct link.
func (t *Tb7) Unlock(ctx context.Context, link string) (Direct, error) {
	if err := t.form.lock(ctx); err != nil {
		return Direct{}, err
	}
	defer t.form.unlock()
	if _, err := t.panel(ctx, "/mojekonto/sciagaj", url.Values{"step": {"1"}, "content": {link}}); err != nil {
		return Direct{}, err
	}
	html, err := t.panel(ctx, "/mojekonto/sciagaj", url.Values{"step": {"2"}, "0": {"on"}})
	if err != nil {
		return Direct{}, err
	}
	m := tb7DownloadLink.FindStringSubmatch(html)
	if m == nil || !strings.HasPrefix(m[1], "http") {
		return Direct{}, fmt.Errorf("%s /mojekonto/sciagaj: no direct link returned", t.site.id)
	}
	return Direct{URL: strings.ReplaceAll(m[1], "&amp;", "&")}, nil
}

// refusal reads the reasons the panel gives for not taking a link: a
// sentence about the limit, or a redirect to an error page named in its path.
func (t *Tb7) refusal(path, html string, at *url.URL) error {
	prefix := t.site.id + " " + path + ": "
	if m := tb7LimitShort.FindStringSubmatch(html); m != nil {
		return errors.New(prefix + "the traffic left is too short, " + m[1] + " more are needed")
	}
	switch p := at.Path; {
	case strings.Contains(p, "invaliduserpass"):
		return errors.New(prefix + "the username or password was refused")
	case strings.Contains(p, "notransfer"):
		return errors.New(prefix + "no traffic is left")
	case strings.Contains(p, "serviceunavailable"):
		return errors.New(prefix + "this hoster is unavailable right now")
	case strings.Contains(p, "connecterror"):
		return errors.New(prefix + "the hoster could not be reached")
	}
	return nil
}

// Account reads the account page. A premium period shows its end, in Polish
// time but read as UTC since the page names no zone; without one the account
// is free. The traffic left for the hosters with a limit is all it reports.
func (t *Tb7) Account(ctx context.Context) (AccountInfo, error) {
	html, err := t.panel(ctx, "/mojekonto", nil)
	if err != nil {
		return AccountInfo{}, err
	}
	m := tb7Expiry.FindStringSubmatch(html)
	if m == nil {
		return AccountInfo{Tier: "free"}, nil
	}
	info := AccountInfo{Tier: "premium"}
	if day, err := time.Parse("02.01.2006 15:04", m[1]+"."+m[2]+"."+m[3]+" "+m[4]+":"+m[5]); err == nil {
		info.ExpiresAt = day
	}
	if tb7Unlimited.MatchString(html) {
		info.Traffic.Unlimited = true
	} else if left := tb7Left.FindStringSubmatch(html); left != nil {
		size := strings.ReplaceAll(strings.TrimSpace(left[1]), ",", ".")
		// Only what is left is reported, so it becomes an allowance with
		// nothing spent, which reads back as the amount left.
		info.Traffic.LimitBytes = textSize(json.RawMessage(strconv.Quote(size)))
	}
	return info, nil
}
