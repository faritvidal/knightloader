package upstore

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// DefaultSite is where Upstore's pages answer.
const DefaultSite = "https://upstore.net"

// maxPage caps how much of a page is read. A file page is some 15 KB.
const maxPage = 1 << 20

// maxLoginCaptchas is how often one sign-in asks for the login page's
// picture captcha.
const maxLoginCaptchas = 2

// The answers that settle a download, whoever tries again.
var (
	ErrGone        = errors.New("upstore: the file has been deleted or never existed")
	ErrNoLogin     = errors.New("upstore: no Upstore login is stored")
	ErrNotPremium  = errors.New("upstore: the login has no premium, so the download goes out for free")
	ErrTraffic     = errors.New("upstore: the account has no traffic left for today")
	ErrPremiumOnly = errors.New("upstore: Upstore keeps this file for premium accounts")
	// ErrBusy is Upstore having no server or slot for the download at the
	// moment.
	ErrBusy = errors.New("upstore: Upstore has no download server or slot for this file at the moment")
	// errSignedOut is a session Upstore has forgotten.
	errSignedOut = errors.New("upstore: Upstore signed the session out")
)

// LoginError is Upstore turning the login down.
type LoginError = ownlogin.LoginError

// Account is what Upstore says about a login.
type Account = ownlogin.Account

// Client reads Upstore's pages and sends its forms.
type Client struct {
	hc *http.Client
	// direct is hc without following redirects, since a premium download
	// link is the redirect itself.
	direct *http.Client
	site   string
}

// NewClient asks site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	direct := *hc
	direct.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{hc: hc, direct: &direct, site: strings.TrimSuffix(site, "/")}
}

// File is what a file page says about its file.
type File struct {
	Name string
	Size int64
}

var (
	namePattern  = regexp.MustCompile(`<h2 style="margin:0">([^<]+)</h2>\s*<div class="comment">([^<]+)<`)
	titlePattern = regexp.MustCompile(`<title>Download file ([^<]*?) &mdash;`)
	errorPattern = regexp.MustCompile(`<span class="error"[^>]*>([^<]+)</span>`)
	logoutMark   = regexp.MustCompile(`account/logout/?"`)
)

// page is the address of a file's page on the client's site.
func (c *Client) page(id string) string { return c.site + "/" + id }

// File reads the name and size of the file id from its page, which needs no
// login.
func (c *Client) File(ctx context.Context, id string) (File, error) {
	body, _, err := c.get(ctx, c.hc, c.page(id), "")
	if err != nil {
		return File{}, err
	}
	if gone(body) {
		return File{}, ErrGone
	}
	return readFile(body), nil
}

func readFile(body string) File {
	var f File
	if m := namePattern.FindStringSubmatch(body); m != nil {
		f.Name, f.Size = strings.TrimSpace(html.UnescapeString(m[1])), parseSize(m[2])
	} else if m := titlePattern.FindStringSubmatch(body); m != nil {
		f.Name = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	return f
}

func gone(body string) bool {
	m := errorPattern.FindStringSubmatch(body)
	return m != nil && strings.EqualFold(strings.TrimSpace(m[1]), "File not found")
}

// pageError reads the refusal a file page or a form's answer shows, nil for
// none.
func pageError(body string) error {
	m := errorPattern.FindStringSubmatch(body)
	if m == nil {
		return nil
	}
	msg := strings.TrimSpace(html.UnescapeString(m[1]))
	low := strings.ToLower(msg)
	switch {
	case low == "file not found":
		return ErrGone
	case strings.Contains(low, "file size is larger than"), strings.Contains(low, "only with premium"),
		strings.Contains(low, "available only for premium users"):
		return ErrPremiumOnly
	case strings.Contains(low, "under maintenance"), strings.Contains(low, "overloaded"),
		strings.Contains(low, "no slots for free users"), strings.Contains(low, "server with file not found"):
		return fmt.Errorf("%w (%s)", ErrBusy, msg)
	case strings.Contains(low, "captcha"):
		return errCaptchaRefused
	}
	return fmt.Errorf("upstore: %s", msg)
}

var (
	loginCaptchaPattern = regexp.MustCompile(`/captcha/\?\d+`)
	wrongLoginPattern   = regexp.MustCompile(`>\s*Wrong email or password\.\s*<`)
)

// Login signs user in and returns the session's cookies as the token the
// other calls go with, and the account. A picture captcha the sign-in asks
// for goes to ask, nil for nobody.
func (c *Client) Login(ctx context.Context, user, password string, ask func(hoster.Captcha) (string, error)) (string, Account, error) {
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar
	form := url.Values{"email": {user}, "password": {password}, "send": {"Login"}, "url": {c.site + "/"}}
	for asked := 0; ; asked++ {
		body, err := c.post(ctx, &hc, c.site+"/account/login/", form, "")
		if err != nil {
			return "", Account{}, err
		}
		switch {
		case wrongLoginPattern.MatchString(body):
			return "", Account{}, &LoginError{Msg: "upstore: Upstore turned the login down, so check the email address and password"}
		case logoutMark.MatchString(body):
			token := sessionCookies(jar, c.site)
			a, err := c.Account(ctx, token)
			return token, a, err
		}
		img := loginCaptchaPattern.FindString(body)
		if img == "" {
			return "", Account{}, errors.New("upstore: the sign-in answered with a page that neither signs in nor says why")
		}
		if ask == nil || asked == maxLoginCaptchas {
			return "", Account{}, &LoginError{Msg: "upstore: Upstore asks for a captcha at sign-in, so sign in once on its website", Captcha: true}
		}
		pic, err := c.raw(ctx, &hc, c.site+img)
		if err != nil {
			return "", Account{}, err
		}
		answer, err := ask(hoster.Captcha{Kind: hoster.Image, Image: pic, PageURL: c.site + "/account/login/"})
		if err != nil {
			return "", Account{}, &LoginError{Msg: "upstore: nobody answered the captcha Upstore asks for at sign-in", Captcha: true}
		}
		form.Set("captcha", answer)
	}
}

// sessionCookies writes the cookies jar holds for site as a Cookie header.
func sessionCookies(jar http.CookieJar, site string) string {
	u, err := url.Parse(site + "/")
	if err != nil {
		return ""
	}
	var out []string
	for _, ck := range jar.Cookies(u) {
		if ck.Name != "lang" {
			out = append(out, ck.Name+"="+ck.Value)
		}
	}
	return strings.Join(out, "; ")
}

var (
	trafficPattern  = regexp.MustCompile(`(?i)Downloaded in last \d+ hours: ([\d.]+) of ([\d.]+) GB`)
	tillPattern     = regexp.MustCompile(`(?i)premium till\s*(\d{1,2}/\d{1,2}/\d{2})`)
	tillLongPattern = regexp.MustCompile(`(?i)premium till\s*([a-z.]+\s*\d{1,2}\s*,\s*\d{2,4})`)
)

// Account reads the account behind token from its download statistics,
// which name the plan and the traffic of the last day.
func (c *Client) Account(ctx context.Context, token string) (Account, error) {
	body, _, err := c.get(ctx, c.hc, c.site+"/stat/download/?lang=en", token)
	if err != nil {
		return Account{}, err
	}
	if !logoutMark.MatchString(body) {
		return Account{}, errSignedOut
	}
	return readAccount(body, time.Now()), nil
}

func readAccount(body string, now time.Time) Account {
	var a Account
	low := strings.ToLower(body)
	switch {
	case strings.Contains(low, "eternal premium"), strings.Contains(low, "unlimited premium"):
		a.Premium = true
	default:
		if until, ok := premiumTill(body); ok {
			a.Expiry = until
			a.Premium = until.After(now)
		}
	}
	if m := trafficPattern.FindStringSubmatch(body); m != nil && a.Premium {
		used, _ := strconv.ParseFloat(m[1], 64)
		total, _ := strconv.ParseFloat(m[2], 64)
		a.TrafficMax = int64(math.Round(total * (1 << 30)))
		a.TrafficLeft = max(a.TrafficMax-int64(math.Round(used*(1<<30))), 0)
		a.TrafficKnown = true
	}
	return a
}

// premiumTill reads the last day of a plan, which runs to that day's end.
func premiumTill(body string) (time.Time, bool) {
	var day time.Time
	var err error
	if m := tillPattern.FindStringSubmatch(body); m != nil {
		day, err = time.Parse("1/2/06", m[1])
	} else if m := tillLongPattern.FindStringSubmatch(body); m != nil {
		s := strings.Join(strings.Fields(strings.ReplaceAll(m[1], ".", "")), " ")
		s = strings.ReplaceAll(s, " ,", ",")
		day, err = time.Parse("January 2, 2006", s)
		if err != nil {
			day, err = time.Parse("Jan 2, 2006", s)
		}
	} else {
		return time.Time{}, false
	}
	if err != nil {
		return time.Time{}, false
	}
	return day.AddDate(0, 0, 1), true
}

var (
	premiumLimitPattern = regexp.MustCompile(`It is strange, but you have reached a download limit for today`)
	okLinkPattern       = regexp.MustCompile(`"ok"\s*:\s*"(https?:[^"]+)"`)
)

// PremiumLink asks for the download link of the file id on the session
// token. Upstore redirects a premium account straight to the file unless the
// account turned that off, and hands the link out on request otherwise.
func (c *Client) PremiumLink(ctx context.Context, token, id string) (string, error) {
	req, err := c.request(ctx, http.MethodGet, c.page(id), nil, token)
	if err != nil {
		return "", err
	}
	resp, err := c.direct.Do(req)
	if err != nil {
		return "", fmt.Errorf("upstore: the file page: %w", httpx.StripURL(err))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	resp.Body.Close()
	if err != nil {
		return "", fmt.Errorf("upstore: the file page: %w", httpx.StripURL(err))
	}
	if loc := resp.Header.Get("Location"); loc != "" && resp.StatusCode/100 == 3 {
		target, err := req.URL.Parse(loc)
		if err != nil {
			return "", fmt.Errorf("upstore: the file page redirects nowhere: %w", err)
		}
		return target.String(), nil
	}
	switch {
	case premiumLimitPattern.Match(body):
		return "", ErrTraffic
	case gone(string(body)):
		return "", ErrGone
	case !logoutMark.Match(body):
		return "", errSignedOut
	}
	answer, err := c.post(ctx, c.hc, c.site+"/load/premium/", url.Values{"js": {"1"}, "hash": {id}}, token)
	if err != nil {
		return "", err
	}
	if m := okLinkPattern.FindStringSubmatch(answer); m != nil {
		return strings.ReplaceAll(html.UnescapeString(m[1]), `\/`, "/"), nil
	}
	switch {
	case premiumLimitPattern.MatchString(answer):
		return "", ErrTraffic
	case strings.Contains(strings.ToLower(answer), "temporarily unavailable"):
		return "", ErrBusy
	}
	return "", errors.New("upstore: the premium download was answered without a link")
}

func (c *Client) request(ctx context.Context, method, target string, form url.Values, token string) (*http.Request, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	cookie := "lang=en"
	if token != "" {
		cookie += "; " + token
	}
	req.Header.Set("Cookie", cookie)
	return req, nil
}

func (c *Client) get(ctx context.Context, hc *http.Client, target, token string) (string, int, error) {
	req, err := c.request(ctx, http.MethodGet, target, nil, token)
	if err != nil {
		return "", 0, err
	}
	return c.do(hc, req)
}

func (c *Client) post(ctx context.Context, hc *http.Client, target string, form url.Values, token string) (string, error) {
	req, err := c.request(ctx, http.MethodPost, target, form, token)
	if err != nil {
		return "", err
	}
	req.Header.Set("Referer", target)
	body, _, err := c.do(hc, req)
	return body, err
}

func (c *Client) do(hc *http.Client, req *http.Request) (string, int, error) {
	what := strings.TrimPrefix(req.URL.Path, "/")
	resp, err := hc.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("upstore: %s: %w", what, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return "", 0, fmt.Errorf("upstore: %s: %w", what, httpx.StripURL(err))
	}
	if resp.StatusCode >= http.StatusInternalServerError {
		return "", resp.StatusCode, fmt.Errorf("upstore: %s answered %d", what, resp.StatusCode)
	}
	return string(b), resp.StatusCode, nil
}

// raw fetches a picture.
func (c *Client) raw(ctx context.Context, hc *http.Client, target string) ([]byte, error) {
	req, err := c.request(ctx, http.MethodGet, target, nil, "")
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upstore: the captcha picture: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstore: the captcha picture answered %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxPage))
}

// parseSize reads a size as the site writes it, such as "61.25 MB", in
// binary units. 0 is a size it could not read.
func parseSize(s string) int64 {
	s = strings.TrimSpace(s)
	i := strings.IndexFunc(s, unicode.IsLetter)
	if i < 0 {
		i = len(s)
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s[:i]), ",", ""), 64)
	if err != nil {
		return 0
	}
	shift := 0
	switch strings.ToUpper(strings.TrimSpace(s[i:])) {
	case "", "B", "BYTES":
	case "KB":
		shift = 1
	case "MB":
		shift = 2
	case "GB":
		shift = 3
	case "TB":
		shift = 4
	default:
		return 0
	}
	return int64(math.Round(v * math.Pow(1024, float64(shift))))
}
