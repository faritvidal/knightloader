package turbobit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// maxBody caps how much of an answer is read. A link check of a full batch
// is some 10 kilobytes.
const maxBody = 1 << 20

// maxBatch is as many links as one link check is asked about.
const maxBatch = 50

// The answers that settle a download, whoever tries again. They leave out
// the site, which the backends name in front of them.
var (
	ErrGone       = errors.New("the file has been deleted or never existed")
	ErrNoLogin    = errors.New("no login is stored")
	ErrNotPremium = errors.New("the login has no premium, so its links go out as free downloads")
	ErrTraffic    = errors.New("the account has no traffic left")
	// ErrDenied is premium the site has blocked for now, for logins from too
	// many addresses for instance.
	ErrDenied = errors.New("the site has blocked premium downloads on this account")
	// ErrPremiumOnly is a file its owner keeps for premium accounts.
	ErrPremiumOnly = errors.New("only premium accounts may download this file")
	// ErrBusy is the site turning sign-ins away for a while after too many.
	ErrBusy = errors.New("too many sign-ins, the site asks for a pause")
)

var (
	// errSession is a session the site has ended. Signing in again cures
	// it, so it ends a download only when a fresh session ends too.
	errSession = errors.New("the site ended the session")
	// errCaptchaRefused is the site turning the captcha's answer down.
	errCaptchaRefused = errors.New("the answer to the captcha was not accepted")
	// errExpired is a free download link that timed out before it was
	// fetched.
	errExpired = errors.New("the download link expired before it was fetched")
)

// LoginError is the site turning the login down.
type LoginError = ownlogin.LoginError

// APIError is an answer nothing else here explains, in the site's own words.
type APIError struct {
	Status  int
	Name    string
	Message string
	// needCaptcha is a refused sign-in after which the site takes the
	// next one only with a captcha.
	needCaptcha bool
}

func (e *APIError) Error() string {
	what := strings.TrimSpace(e.Name + " " + e.Message)
	if what == "" {
		what = http.StatusText(e.Status)
	}
	return fmt.Sprintf("%s (status %d)", what, e.Status)
}

// Account is what the site says about a login.
type Account = ownlogin.Account

// Client speaks to the API of one of the sites, the one its web app uses.
type Client struct {
	host Host
	// hc follows no redirect: the API answers a call that wants a session
	// it does not have with one to the login.
	hc *http.Client
}

// NewClient asks h's API through hc.
func NewClient(h Host, hc *http.Client) *Client {
	c := *hc
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	h.API = strings.TrimSuffix(h.API, "/")
	return &Client{host: h, hc: &c}
}

// browser is a client of its own with a cookie jar, as one visit of the
// website is: the steps of a free download hang on its cookies.
func (c *Client) browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar
	return &hc
}

// number is a number the API writes as a number or as a string, maybe with
// a fraction, and as null or false for none.
type number float64

func (n *number) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "null" || s == "" || s == "false" {
		*n = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	*n = number(v)
	return err
}

// File is what the site says about a file.
type File struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size number `json:"size"`
}

// state is what the link checker says about one file.
type state struct {
	Name   string
	Online bool
}

// Check asks the link checker about the files ids, which needs no login. A
// file the checker does not answer for is missing from the map.
func (c *Client) Check(ctx context.Context, ids []string) (map[string]state, error) {
	links := make([]string, len(ids))
	for i, id := range ids {
		links[i] = c.host.link(id)
	}
	body := url.Values{"links": {strings.Join(links, "\n")}}.Encode()
	req, err := c.request(ctx, http.MethodPost, "/links/check", "", strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var out []struct {
		ID     *string `json:"id"`
		Name   *string `json:"name"`
		Status string  `json:"status"`
	}
	if _, err := c.send(c.hc, req, &out); err != nil {
		return nil, err
	}
	states := map[string]state{}
	for _, f := range out {
		if f.ID == nil || *f.ID == "" {
			continue
		}
		s := state{Online: f.Status == "active"}
		if f.Name != nil {
			s.Name = *f.Name
		}
		if f.Status == "active" || f.Status == "inactive" {
			states[*f.ID] = s
		}
	}
	return states, nil
}

// fileInfo is the file page's own question about a file. With a premium
// session it carries the download links.
type fileInfo struct {
	File        File     `json:"file"`
	Premium     bool     `json:"premium"`
	NeedCaptcha bool     `json:"needCaptcha"`
	Links       []string `json:"downloadUrls"`
	PremiumOnly bool     `json:"premiumOnlyDownload"`
}

// info asks about the file id as its file page does, through hc and on the
// session token, "" for none.
func (c *Client) info(ctx context.Context, hc *http.Client, token, id string) (fileInfo, error) {
	var out fileInfo
	in := map[string]any{"fileId": id, "referrer": nil, "site": nil, "shortDomain": ""}
	err := c.call(ctx, hc, http.MethodPost, "/download/info", token, in, &out)
	return out, err
}

// captchaSetting is the captcha the site asks for at the moment, which it
// picks itself.
type captchaSetting struct {
	Driver string `json:"driver"`
	Index  int    `json:"index"`
	Key    string `json:"publicKey"`
}

// captchaKinds are the site's captcha drivers KnightLoader can have
// answered. Its others are a proof of work and an image of its own.
var captchaKinds = map[string]hoster.CaptchaKind{
	"turnstile": hoster.Turnstile, "recaptcha2": hoster.Recaptcha, "hcaptcha": hoster.HCaptcha,
}

// captcha asks which captcha the site wants answered on page.
func (c *Client) captcha(ctx context.Context, hc *http.Client, page string) (hoster.Captcha, int, error) {
	var set captchaSetting
	if err := c.call(ctx, hc, http.MethodGet, "/captcha", "", nil, &set); err != nil {
		return hoster.Captcha{}, 0, err
	}
	kind, ok := captchaKinds[set.Driver]
	if !ok || set.Key == "" {
		return hoster.Captcha{}, 0, fmt.Errorf("the site asks for a %q captcha, which KnightLoader cannot have answered", set.Driver)
	}
	return hoster.Captcha{Kind: kind, SiteKey: set.Key, PageURL: page}, set.Index, nil
}

// premiumInfo is what the site says about the premium of a login. The
// traffic is in gigabytes.
type premiumInfo struct {
	Status  string `json:"status"`
	BanInfo *struct {
		Type string `json:"banType"`
		End  string `json:"end"`
	} `json:"banInfo"`
	ExpiredAt         string `json:"expiredAt"`
	DayTrafficLeft    number `json:"dayTrafficLeft"`
	DayTrafficLimit   number `json:"dayTrafficLimit"`
	MonthTrafficLeft  number `json:"monthTrafficLeft"`
	MonthTrafficLimit number `json:"monthTrafficLimit"`
}

// The bans that stand for traffic used up, by the day and by the month.
const (
	banDay   = "download_d_limit"
	banMonth = "download_m_limit"
)

// account reads the account from what the site says about its premium. A
// premium the site has banned for the day's or month's traffic is premium
// without traffic until the ban ends.
func (p premiumInfo) account() Account {
	a := Account{Premium: p.Status == "active" || p.Status == "banned", Expiry: siteTime(p.ExpiredAt)}
	if !a.Premium {
		return a
	}
	a.TrafficMax = gigabytes(p.DayTrafficLimit)
	switch {
	case p.Status == "banned" && p.BanInfo != nil && (p.BanInfo.Type == banDay || p.BanInfo.Type == banMonth):
		a.TrafficKnown = true
		a.QuotaReset = siteTime(p.BanInfo.End)
	case p.Status == "active" && p.DayTrafficLimit > 0:
		left := p.DayTrafficLeft
		if p.MonthTrafficLimit > 0 {
			left = min(left, p.MonthTrafficLeft)
		}
		a.TrafficLeft, a.TrafficKnown = max(gigabytes(left), 0), true
	}
	return a
}

// ban is why the site holds premium downloads back, "" for nothing or for
// traffic used up, which the account's traffic tells.
func (p premiumInfo) ban() string {
	if p.Status != "banned" || p.BanInfo == nil || p.BanInfo.Type == banDay || p.BanInfo.Type == banMonth {
		return ""
	}
	if p.BanInfo.Type == "" {
		return "blocked"
	}
	return p.BanInfo.Type
}

func gigabytes(n number) int64 { return int64(float64(n) * (1 << 30)) }

// siteTimes are the ways the site writes a time, which its web app shows as
// it comes.
var siteTimes = []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02", "02.01.2006 15:04:05", "02.01.2006 15:04", "02.01.2006"}

// siteTime reads a time the site writes, the zero time for one that does not
// read.
func siteTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range siteTimes {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// Login signs in and reads the account and its ban, as Account does. The
// session is the cookies the sign-in set, which go along as one Cookie
// header. A captcha the sign-in asks for goes to ask once, and turns the
// login down where ask is nil.
func (c *Client) Login(ctx context.Context, user, password string, ask func(hoster.Captcha) (string, error)) (string, Account, string, error) {
	hc := c.browser()
	answer, index := "", 0
	for asked := false; ; asked = true {
		in := map[string]any{"email": user, "password": password, "captcha": true, "captchaResponse": answer, "captchaIndex": index}
		err := c.call(ctx, hc, http.MethodPost, "/auth/login", "", in, nil)
		if err == nil {
			token := sessionOf(hc.Jar, c.host.API)
			if token == "" {
				return "", Account{}, "", errors.New("the sign-in set no session")
			}
			acct, ban, err := c.Account(ctx, token)
			return token, acct, ban, err
		}
		var api *APIError
		errors.As(err, &api)
		// The site also words a login it takes only with a captcha as a
		// wrong password, so that one gets a captcha before it counts as
		// wrong.
		wantsCaptcha := errors.Is(err, errCaptchaRefused) || api != nil && api.needCaptcha
		switch {
		case wantsCaptcha && !asked && ask != nil:
			var page hoster.Captcha
			if page, index, err = c.captcha(ctx, hc, "https://"+c.host.Site+"/login"); err != nil {
				return "", Account{}, "", err
			}
			if answer, err = ask(page); err != nil {
				return "", Account{}, "", err
			}
		case api != nil && api.Name == "password_incorrect":
			return "", Account{}, "", &LoginError{Captcha: api.needCaptcha && ask == nil,
				Msg: "the site turned the login down, so check the email address and password"}
		case errors.Is(err, errCaptchaRefused) && ask == nil:
			return "", Account{}, "", &LoginError{Captcha: true, Msg: "the site wants a captcha solved at sign-in, and no captcha service or phone is there to answer it"}
		case errors.Is(err, errCaptchaRefused):
			return "", Account{}, "", &LoginError{Captcha: true, Msg: "the site wants a captcha solved at sign-in, and the answer was not accepted"}
		case api != nil && api.Name == "validation_failed":
			return "", Account{}, "", &LoginError{Msg: "the site does not take this email address and password"}
		default:
			return "", Account{}, "", err
		}
	}
}

// sessionOf writes the cookies jar holds for api as one Cookie header.
func sessionOf(jar http.CookieJar, api string) string {
	u, err := url.Parse(api)
	if err != nil {
		return ""
	}
	var parts []string
	for _, ck := range jar.Cookies(u) {
		parts = append(parts, ck.Name+"="+ck.Value)
	}
	return strings.Join(parts, "; ")
}

// Account reads the premium behind the session token and why the site holds
// it back, "" for nothing.
func (c *Client) Account(ctx context.Context, token string) (Account, string, error) {
	var p premiumInfo
	if err := c.call(ctx, c.hc, http.MethodGet, "/premium/info", token, nil, &p); err != nil {
		return Account{}, "", err
	}
	return p.account(), p.ban(), nil
}

// premiumCaptcha sends the answer to the captcha a premium download asks for
// and returns the download links it buys.
func (c *Client) premiumCaptcha(ctx context.Context, token, id, answer string, index int) ([]string, error) {
	var out struct {
		Links []string `json:"downloadUrls"`
	}
	in := map[string]any{"fileId": id, "captchaResponse": answer, "captchaIndex": index}
	err := c.call(ctx, c.hc, http.MethodPost, "/download/premium/dhc", token, in, &out)
	return out.Links, err
}

func (c *Client) request(ctx context.Context, method, path, token string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.host.API+path, body)
	if err != nil {
		return nil, err
	}
	// The API answers the website, a host of its own, as a browser asks it.
	req.Header.Set("Origin", "https://"+c.host.Site)
	req.Header.Set("Referer", "https://"+c.host.Site+"/")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Cookie", token)
	}
	return req, nil
}

// call sends in as JSON, nil for no body, through hc on the session token, ""
// for none, and decodes the answer into out, nil for an answer that is not
// read.
func (c *Client) call(ctx context.Context, hc *http.Client, method, path, token string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := c.request(ctx, method, path, token, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.send(hc, req, out)
	// The web app signs the user out when an answer to a session's call
	// comes without this header, and so does the client.
	if err == nil && token != "" && resp.Header.Get("X-Logged-In") == "" {
		return errSession
	}
	return err
}

// send sends req through hc and decodes a 2xx answer into out.
func (c *Client) send(hc *http.Client, req *http.Request, out any) (*http.Response, error) {
	what := strings.TrimPrefix(req.URL.Path, "/api/")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, httpx.StripURL(err))
	}
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400 && req.Header.Get("Cookie") != "":
		return nil, errSession
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return nil, refusal(resp.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, fmt.Errorf("the answer to %s does not read: %w", what, err)
		}
	}
	return resp, nil
}

// refusal reads an answer the API turned a call down with. A file the API
// does not know is a plain 404 page on some calls.
func refusal(status int, raw []byte) error {
	var r struct {
		Name    string          `json:"error_name"`
		Message string          `json:"message"`
		Errors  map[string]any  `json:"errors"`
		Data    json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(raw, &r)
	switch {
	case r.Name == "invalid_captcha", r.Errors["captcha"] != nil:
		return errCaptchaRefused
	case r.Name == "file_not_found_in_storages":
		return fmt.Errorf("%w: the site has lost it from its storage", ErrGone)
	case status == http.StatusNotFound:
		return ErrGone
	case status == http.StatusConflict:
		return errExpired
	case status == http.StatusTooManyRequests:
		return ErrBusy
	}
	e := &APIError{Status: status, Name: r.Name, Message: r.Message}
	var data struct {
		NeedCaptcha bool `json:"needCaptcha"`
	}
	if json.Unmarshal(r.Data, &data) == nil {
		e.needCaptcha = data.NeedCaptcha
	}
	return e
}
