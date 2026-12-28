package gigapeta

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

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// DefaultSite is where GigaPeta's pages answer.
const DefaultSite = "https://gigapeta.com"

// maxPage caps how much of a page is read. GigaPeta's pages are some 15 KB.
const maxPage = 1 << 20

// The answers that settle a download, whoever tries again.
var (
	ErrGone       = errors.New("gigapeta: the file has been deleted or never existed")
	ErrNoLogin    = errors.New("gigapeta: no GigaPeta login is stored")
	ErrNotPremium = errors.New("gigapeta: the login has no premium, so the download goes out for free")
	// ErrAccountOnly is a file GigaPeta hands out to signed-in users only.
	ErrAccountOnly = errors.New("gigapeta: GigaPeta hands this file out to signed-in users only")
	// ErrBusy is GigaPeta saying the file cannot be fetched for the moment.
	ErrBusy = errors.New("gigapeta: GigaPeta says the file is temporarily not available")
	// ErrThreads is GigaPeta seeing a download from this address already.
	ErrThreads = errors.New("gigapeta: GigaPeta sees a download from this address already")
)

// LoginError is GigaPeta turning the login down.
type LoginError = ownlogin.LoginError

var errRefused = &LoginError{Msg: "gigapeta: GigaPeta turned the login down, so check the user name and password"}

// errSignedOut is a session GigaPeta has ended.
var errSignedOut = errors.New("gigapeta: GigaPeta has ended the session")

// Client reads GigaPeta's pages and sends its forms.
type Client struct {
	hc *http.Client
	// direct is hc without following redirects, since a download link comes
	// as a redirect.
	direct *http.Client
	site   string
}

// NewClient asks site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	direct := *hc
	direct.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{hc: hc, direct: &direct, site: strings.TrimSuffix(site, "/")}
}

// Account is what GigaPeta says about a login.
type Account = ownlogin.Account

// File is what a file page says about its file.
type File struct {
	Name string
	Size int64
}

// The page markup below comes from JDownloader's plugin rather than from a
// page we saw: the name and size cells, the error box, the account lines and
// the wait after a free download.
var (
	infoPattern    = regexp.MustCompile(`(?s)<img src="[^"]*" alt="file" />-->(.*?)</td>.*?</tr>.*?<tr>.*?<th>.*?</th>.*?<td>(.*?)</td>`)
	pageError      = regexp.MustCompile(`<div id="page_error">`)
	premiumPattern = regexp.MustCompile(`You have <b>premium</b> account till(.*?)</p>`)
	nextPattern    = regexp.MustCompile(`(?is)You will get ability to download next file after.*?\.\s*</b>`)
	hoursPattern   = regexp.MustCompile(`(\d+)\s*hr\.`)
	minsPattern    = regexp.MustCompile(`(\d+)\s*min\.`)
	secsPattern    = regexp.MustCompile(`(\d+)\s*sec\.`)
)

var (
	gonePattern  = regexp.MustCompile(`class="big_error">\s*404\s*<`)
	formPattern  = regexp.MustCompile(`(?is)<form\b([^>]*)>(.*?)</form>`)
	inputPattern = regexp.MustCompile(`(?is)<input\b([^>]*)>`)
	attrPattern  = regexp.MustCompile(`(?s)([\w-]+)\s*=\s*"([^"]*)"`)
)

const (
	threadsText   = "All threads for IP"
	busyText      = "Due to technical reasons, file is temporarily not available"
	accountText   = "To download this file please"
	premiumLayout = "02.01.2006 15:04"
)

func attrs(tag string) map[string]string {
	out := map[string]string{}
	for _, m := range attrPattern.FindAllStringSubmatch(tag, -1) {
		out[strings.ToLower(m[1])] = html.UnescapeString(m[2])
	}
	return out
}

// form is one form of a page, with the fields it would send.
type form struct {
	attrs  map[string]string
	fields url.Values
	submit string
}

func forms(body string) []form {
	var out []form
	for _, m := range formPattern.FindAllStringSubmatch(body, -1) {
		f := form{attrs: attrs(m[1]), fields: url.Values{}}
		for _, in := range inputPattern.FindAllStringSubmatch(m[2], -1) {
			a := attrs(in[1])
			switch {
			case a["name"] == "":
			case strings.EqualFold(a["type"], "submit"):
				if f.submit == "" {
					f.submit = a["value"]
				}
			default:
				f.fields.Set(a["name"], a["value"])
			}
		}
		out = append(out, f)
	}
	return out
}

// page is a file page as GigaPeta answered it.
type page struct {
	File
	url  string
	body string
}

// filePage reads the page of the file id through hc. A page that names no
// file is an error rather than a gone file, since only a changed layout
// would hide the name of a file that is there.
func (c *Client) filePage(ctx context.Context, hc *http.Client, id string, cookie string) (page, error) {
	p := page{url: c.site + "/dl/" + id}
	body, status, _, err := c.get(ctx, hc, p.url, cookie)
	if err != nil {
		return p, err
	}
	p.body = body
	switch {
	case status == http.StatusNotFound || gonePattern.MatchString(body):
		return p, ErrGone
	case status != http.StatusOK:
		return p, fmt.Errorf("gigapeta: the file page answered %d", status)
	case pageError.MatchString(body) && !strings.Contains(body, accountText) && pageState(body) == nil:
		return p, ErrGone
	}
	m := infoPattern.FindStringSubmatch(body)
	if m == nil {
		return p, errors.New("gigapeta: the file page names no file")
	}
	p.Name = strings.TrimSpace(html.UnescapeString(m[1]))
	p.Size = parseSize(html.UnescapeString(m[2]))
	return p, nil
}

// File reads the name and size of the file id, which needs no login.
func (c *Client) File(ctx context.Context, id string) (File, error) {
	p, err := c.filePage(ctx, c.hc, id, langCookie)
	return p.File, err
}

// pageState is what a file page says against a download of its file.
func pageState(body string) error {
	switch {
	case strings.Contains(body, threadsText):
		return ErrThreads
	case strings.Contains(body, busyText):
		return ErrBusy
	}
	return nil
}

// langCookie asks for the English pages, whose words the client reads.
const langCookie = "lang=us"

// Login signs user and password in through the home page's form and returns
// the session's cookies as the token the other calls go with.
func (c *Client) Login(ctx context.Context, user, password string) (string, Account, error) {
	jar, _ := cookiejar.New(nil)
	site, err := url.Parse(c.site)
	if err != nil {
		return "", Account{}, err
	}
	jar.SetCookies(site, []*http.Cookie{{Name: "lang", Value: "us"}})
	hc := *c.hc
	hc.Jar = jar
	body, _, _, err := c.get(ctx, &hc, c.site+"/", "")
	if err != nil {
		return "", Account{}, err
	}
	var sign *form
	for _, f := range forms(body) {
		if _, ok := f.fields["auth_token"]; ok {
			sign = &f
			break
		}
	}
	if sign == nil {
		return "", Account{}, errors.New("gigapeta: the home page has no sign-in form")
	}
	sign.fields.Set("auth_login", user)
	sign.fields.Set("auth_passwd", password)
	body, _, _, err = c.post(ctx, &hc, c.site+"/", sign.fields, "")
	if err != nil {
		return "", Account{}, err
	}
	if !signedIn(body) {
		return "", Account{}, errRefused
	}
	var cookies []string
	for _, ck := range jar.Cookies(site) {
		cookies = append(cookies, ck.Name+"="+ck.Value)
	}
	token := strings.Join(cookies, "; ")
	if !premiumPattern.MatchString(body) {
		acct, err := c.Account(ctx, token)
		return token, acct, err
	}
	acct, err := readAccount(body)
	return token, acct, err
}

// Account reads the account behind the session token from the home page,
// which also proves the session still holds.
func (c *Client) Account(ctx context.Context, token string) (Account, error) {
	body, _, _, err := c.get(ctx, c.hc, c.site+"/", token)
	if err != nil {
		return Account{}, err
	}
	if !signedIn(body) {
		return Account{}, errSignedOut
	}
	return readAccount(body)
}

func signedIn(body string) bool {
	return strings.Contains(body, `id="authinfo"`) || strings.Contains(body, "?exit")
}

// readAccount reads the plan from a page a signed-in user sees. GigaPeta
// names no traffic limit, so the traffic stays unknown.
func readAccount(body string) (Account, error) {
	m := premiumPattern.FindStringSubmatch(body)
	if m == nil {
		return Account{}, nil
	}
	until, err := time.Parse(premiumLayout, strings.TrimSpace(m[1]))
	if err != nil {
		return Account{}, fmt.Errorf("gigapeta: the premium's end %q does not read", strings.TrimSpace(m[1]))
	}
	if !until.After(time.Now()) {
		return Account{Expiry: until}, nil
	}
	return Account{Premium: true, Expiry: until}, nil
}

// PremiumLink asks for the download link of the file id on the session
// token. GigaPeta answers a premium user with a redirect to the file, or
// with a page whose download form does.
func (c *Client) PremiumLink(ctx context.Context, id, token string) (string, error) {
	at := c.site + "/dl/" + id
	body, status, loc, err := c.get(ctx, c.direct, at, token)
	if err != nil {
		return "", err
	}
	if link := c.away(at, loc); link != "" {
		return link, nil
	}
	if status == http.StatusNotFound || gonePattern.MatchString(body) {
		return "", ErrGone
	}
	if err := pageState(body); err != nil {
		return "", err
	}
	if !signedIn(body) {
		return "", errSignedOut
	}
	fs := forms(body)
	if len(fs) == 0 {
		return "", errors.New("gigapeta: the file page offers no download")
	}
	f := fs[0]
	for _, g := range fs {
		if strings.EqualFold(g.submit, "Download") {
			f = g
			break
		}
	}
	if f.submit != "" {
		f.fields.Set("download", f.submit)
	}
	action, err := c.ownPage(at, f.attrs["action"])
	if err != nil {
		return "", err
	}
	body, _, loc, err = c.post(ctx, c.direct, action, f.fields, token)
	if err != nil {
		return "", err
	}
	if link := c.away(at, loc); link != "" {
		return link, nil
	}
	if err := pageState(body); err != nil {
		return "", err
	}
	return "", errors.New("gigapeta: the download form was answered without a link")
}

// away is the redirect loc taken from the page at, "" for none or one that
// leads back to a file page or the home page, which is no download.
func (c *Client) away(at, loc string) string {
	if loc == "" {
		return ""
	}
	u, err := url.Parse(at)
	if err == nil {
		u, err = u.Parse(loc)
	}
	if err != nil {
		return ""
	}
	site, _ := url.Parse(c.site)
	if site != nil && strings.EqualFold(u.Host, site.Host) && (u.Path == "" || u.Path == "/" || strings.HasPrefix(u.Path, "/dl/")) {
		return ""
	}
	return u.String()
}

// ownPage resolves the form action ref on the page at, which has to stay on
// the site, as the session goes along.
func (c *Client) ownPage(at, ref string) (string, error) {
	action, err := resolve(at, ref)
	if err != nil {
		return "", err
	}
	site, err := url.Parse(c.site)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(action)
	if err != nil {
		return "", err
	}
	if u = httpx.KeepTLS(site, u); u.Scheme != site.Scheme || !strings.EqualFold(u.Host, site.Host) {
		return "", errors.New("gigapeta: the download form leads to another site")
	}
	return u.String(), nil
}

func resolve(base, ref string) (string, error) {
	b, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	r, err := b.Parse(ref)
	if err != nil {
		return "", fmt.Errorf("gigapeta: the form goes nowhere: %w", err)
	}
	return r.String(), nil
}

// get reads target through hc, with cookie as the Cookie header unless hc
// keeps a jar. It returns the start of the body, the status and any
// redirect's Location.
func (c *Client) get(ctx context.Context, hc *http.Client, target, cookie string) (string, int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", 0, "", err
	}
	return c.do(hc, req, cookie)
}

func (c *Client) post(ctx context.Context, hc *http.Client, target string, fields url.Values, cookie string) (string, int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(fields.Encode()))
	if err != nil {
		return "", 0, "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(hc, req, cookie)
}

func (c *Client) do(hc *http.Client, req *http.Request, cookie string) (string, int, string, error) {
	if hc.Jar == nil {
		if cookie == "" {
			cookie = langCookie
		}
		req.Header.Set("Cookie", cookie)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", 0, "", fmt.Errorf("gigapeta: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	if isFile(resp) {
		return "", resp.StatusCode, resp.Header.Get("Location"), errStreamed
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return "", 0, "", fmt.Errorf("gigapeta: %w", httpx.StripURL(err))
	}
	return string(b), resp.StatusCode, resp.Header.Get("Location"), nil
}

// errStreamed is a form that answered with the file itself, which leaves no
// link to hand to the engine.
var errStreamed = errors.New("gigapeta: GigaPeta sent the file in answer to the form, without a link KnightLoader can hand on")

// isFile reports whether resp carries a file rather than a page.
func isFile(resp *http.Response) bool {
	if resp.StatusCode/100 != 2 {
		return false
	}
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Disposition")), "attachment") {
		return true
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	return ct != "" && !strings.HasPrefix(ct, "text/") && !strings.Contains(ct, "json")
}

// nextWait reads the wait before the next free download from body. ok is
// false for a page that names none.
func nextWait(body string) (time.Duration, bool) {
	text := nextPattern.FindString(body)
	if text == "" {
		return 0, false
	}
	var d time.Duration
	for p, unit := range map[*regexp.Regexp]time.Duration{hoursPattern: time.Hour, minsPattern: time.Minute, secsPattern: time.Second} {
		if m := p.FindStringSubmatch(text); m != nil {
			n, _ := strconv.Atoi(m[1])
			d += time.Duration(n) * unit
		}
	}
	return d, true
}

// parseSize reads a size as GigaPeta writes it, such as "349.5 MB", in
// binary units. 0 is a size it could not read.
func parseSize(s string) int64 {
	s = strings.TrimSpace(s)
	i := strings.IndexFunc(s, unicode.IsLetter)
	if i < 0 {
		i = len(s)
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s[:i]), ",", "."), 64)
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
