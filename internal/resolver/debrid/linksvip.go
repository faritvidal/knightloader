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

// LinksVIP talks to linksvip.net the way its website does: the login and the
// link generator answer JSON, while the plan and the hoster list are read off
// the pages. LinksVIP offers no API, and JDownloader's LinksvipNet.java goes
// the same way.
type LinksVIP struct {
	user string
	pass string
	base string
	hc   *http.Client

	mu       loginLock
	loggedIn bool
}

func NewLinksVIP(user, pass string) *LinksVIP {
	jar, _ := cookiejar.New(nil)
	hc := httpx.New(httpx.Options{Class: httpx.ClassDebrid, Internet: true, Timeout: 60 * time.Second})
	hc.Jar = jar
	return &LinksVIP{user: user, pass: pass, base: "https://linksvip.net", hc: hc, mu: newLoginLock()}
}

func (*LinksVIP) ID() string    { return "linksvip" }
func (*LinksVIP) Label() string { return "LinksVIP" }

// linksvipZone is the clock the site's dates are written in; its limits reset
// at midnight GMT+7.
var linksvipZone = time.FixedZone("GMT+7", 7*60*60)

// send GETs path, or POSTs form to it the way the site's scripts do, and
// returns the body.
func (l *LinksVIP) send(ctx context.Context, path string, form url.Values) ([]byte, error) {
	method, body := http.MethodGet, io.Reader(nil)
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, l.base+path, body)
	if err != nil {
		return nil, fmt.Errorf("linksvip %s: %w", path, httpx.StripURL(err))
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	}
	resp, err := l.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("linksvip %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("linksvip %s: %w", path, err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("linksvip %s: %s", path, resp.Status)
	}
	return raw, nil
}

// loginLocked posts the login. l.mu must be held.
func (l *LinksVIP) loginLocked(ctx context.Context) error {
	l.loggedIn = false
	if l.user == "" || l.pass == "" {
		return errors.New("linksvip: a username and a password are required")
	}
	raw, err := l.send(ctx, "/login/", url.Values{"auto_login": {"checked"}, "u": {l.user}, "p": {l.pass}})
	if err != nil {
		return err
	}
	var got struct {
		Status  json.RawMessage `json:"status"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(raw, &got) != nil {
		return errors.New("linksvip /login/: unreadable answer")
	}
	if looseInt(got.Status) != 1 {
		// The message is the site's own, in Vietnamese.
		return fmt.Errorf("linksvip /login/: the login was refused (%s)", strings.TrimSpace(got.Message))
	}
	l.loggedIn = true
	return nil
}

// Authenticate logs in afresh.
func (l *LinksVIP) Authenticate(ctx context.Context) error {
	if err := l.mu.lock(ctx); err != nil {
		return err
	}
	defer l.mu.unlock()
	return l.loginLocked(ctx)
}

// session logs in unless a login is already held, or always when fresh is set.
func (l *LinksVIP) session(ctx context.Context, fresh bool) error {
	if err := l.mu.lock(ctx); err != nil {
		return err
	}
	defer l.mu.unlock()
	if l.loggedIn && !fresh {
		return nil
	}
	return l.loginLocked(ctx)
}

// page reads a page on the session. A page without the logout link was served
// to a guest, so the session is renewed once.
func (l *LinksVIP) page(ctx context.Context, path string) (string, error) {
	for attempt := range 2 {
		if err := l.session(ctx, attempt > 0); err != nil {
			return "", err
		}
		raw, err := l.send(ctx, path, nil)
		if err != nil {
			return "", err
		}
		if strings.Contains(string(raw), "/login/logout.php") {
			return string(raw), nil
		}
	}
	return "", fmt.Errorf("linksvip %s: the site did not keep the login", path)
}

var (
	linksvipBadge  = regexp.MustCompile(`class="badge"[^>]+>(Premium|VIP)</span>`)
	linksvipExpiry = regexp.MustCompile(`Hạn dùng <span [^>]*?>(\d{2}/\d{2}/\d{4} \d{2}:\d{2} (?:AM|PM))</span>`)
)

// linksvipTier reads the plan off the home page: "premium", "vip" or "free",
// which are also the support table's third, second and first column.
func linksvipTier(home string) string {
	if m := linksvipBadge.FindStringSubmatch(home); m != nil {
		return strings.ToLower(m[1])
	}
	return "free"
}

// Account reads the plan and its end off the home page. Neither paid plan has
// a traffic ceiling of its own.
func (l *LinksVIP) Account(ctx context.Context) (AccountInfo, error) {
	home, err := l.page(ctx, "/")
	if err != nil {
		return AccountInfo{}, err
	}
	info := AccountInfo{Tier: linksvipTier(home)}
	if info.Tier == "free" {
		return info, nil
	}
	info.Traffic.Unlimited = true
	if m := linksvipExpiry.FindStringSubmatch(home); m != nil {
		if t, err := time.ParseInLocation("02/01/2006 03:04 PM", m[1], linksvipZone); err == nil {
			info.ExpiresAt = t.UTC()
		}
	}
	return info, nil
}

var (
	linksvipComment   = regexp.MustCompile(`(?s)<!--.*?-->`)
	linksvipSupport   = regexp.MustCompile(`(?s)<table class="table-striped"[^>]*>(.*?)</table>`)
	linksvipLimits    = regexp.MustCompile(`(?s)<table class="table-striped dailylimit"[^>]*>(.*?)</table>`)
	linksvipName      = regexp.MustCompile(`<strong>\s*([^<>]+?)\s*</strong>`)
	linksvipCell      = regexp.MustCompile(`(?s)<td>\s*<center>(.*?)</center>\s*</td>`)
	linksvipLimitHost = regexp.MustCompile(`alt="([^"]+)"`)
	linksvipUsed      = regexp.MustCompile(`class="bw_used">\s*([^<]*?)\s*</td>`)
	linksvipMax       = regexp.MustCompile(`class="bw_max">\s*([^<]*?)\s*</td>`)
)

// linksvipHosts reads the support table for the plan's column, and drops a
// host the daily limit table shows as down or spent.
func linksvipHosts(html, tier string) map[string]bool {
	html = linksvipComment.ReplaceAllString(html, "")
	gone := map[string]bool{}
	if m := linksvipLimits.FindStringSubmatch(html); m != nil {
		for _, row := range strings.Split(m[1], "<tr>") {
			host := linksvipLimitHost.FindStringSubmatch(row)
			if host == nil {
				continue
			}
			d := NormalizeHost(host[1])
			if strings.Contains(row, "down.gif") {
				gone[d] = true
				continue
			}
			used, top := linksvipUsed.FindStringSubmatch(row), linksvipMax.FindStringSubmatch(row)
			if used != nil && top != nil {
				limit := linksvipBytes(top[1])
				if limit > 0 && linksvipBytes(used[1]) >= limit {
					gone[d] = true
				}
			}
		}
	}
	column := map[string]int{"free": 0, "vip": 1, "premium": 2}[tier]
	set := map[string]bool{}
	m := linksvipSupport.FindStringSubmatch(html)
	if m == nil {
		return set
	}
	for _, row := range strings.Split(m[1], "<tr>") {
		name := linksvipName.FindStringSubmatch(row)
		cells := linksvipCell.FindAllStringSubmatch(row, -1)
		if name == nil || len(cells) <= column {
			continue
		}
		// policy_02 is the tick; "Limited" serves a few links a day.
		cell := cells[column][1]
		d := NormalizeHost(name[1])
		if (strings.Contains(cell, "policy_02") || strings.Contains(cell, "Limited")) && strings.Contains(d, ".") && !gone[d] {
			set[d] = true
		}
	}
	return set
}

// linksvipBytes reads a size the page writes as text, such as "10 GB".
func linksvipBytes(s string) int64 {
	return textSize(json.RawMessage(strconv.Quote(s)))
}

// Hosts reads the plan from the home page, then the hosts that plan may use
// from /host-support.html.
func (l *LinksVIP) Hosts(ctx context.Context) (map[string]bool, error) {
	home, err := l.page(ctx, "/")
	if err != nil {
		return nil, err
	}
	html, err := l.page(ctx, "/host-support.html")
	if err != nil {
		return nil, err
	}
	set := linksvipHosts(html, linksvipTier(home))
	if len(set) == 0 {
		return nil, errors.New("linksvip /host-support.html: named no hosts this account may use")
	}
	return set, nil
}

// Unlock posts the link to /GetLinkFs as the generator page does. An answer
// without a link most often means the session lapsed, so it is asked once
// more after a fresh login.
func (l *LinksVIP) Unlock(ctx context.Context, link string) (Direct, error) {
	form := url.Values{"pass": {"undefined"}, "hash": {"undefined"}, "captcha": {""}, "link": {link}}
	for attempt := range 2 {
		if err := l.session(ctx, attempt > 0); err != nil {
			return Direct{}, err
		}
		raw, err := l.send(ctx, "/GetLinkFs", form)
		if err != nil {
			return Direct{}, err
		}
		var got struct {
			Filename string          `json:"filename"`
			Size     json.RawMessage `json:"size"`
			LinkVIP  string          `json:"linkvip"`
		}
		if json.Unmarshal(raw, &got) != nil {
			return Direct{}, errors.New("linksvip /GetLinkFs: unreadable answer")
		}
		if strings.HasPrefix(got.LinkVIP, "http") {
			return Direct{URL: got.LinkVIP, Name: got.Filename, Size: textSize(got.Size)}, nil
		}
	}
	return Direct{}, errors.New("linksvip /GetLinkFs: LinksVIP gave no link for this file")
}
