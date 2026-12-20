package icerbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// The fields of user/account (has_premium, premium.date, package.bandwidth
// and volume, downloaded, downloaded_today), the token of auth/login and the
// url of dl/ticket come from JDownloader's IcerBoxCom plugin, since only a
// login shows them. The calls, the 429 that asks for a reCAPTCHA and its
// keys, files?ids= and the refusals of an unknown token were seen on the
// site.

// DefaultSite is where the API answers.
const DefaultSite = "https://icerbox.com"

// maxBody caps how much of an answer is read.
const maxBody = 1 << 20

// maxBatch is as many files as one files?ids= asks about.
const maxBatch = 50

// The keys of the reCAPTCHAs the website shows at sign-in and in front of a
// premium download once the API answers 429.
const (
	loginKey    = "6LcKRRITAAAAAExk3Pb2MfEBMP7HGTk8HG4cRBXv"
	downloadKey = "6LcQQB8TAAAAAKE6GDqeD-sVOkJtG3DSTjx0sH3v"
)

// The answers that settle a download, whoever tries again.
var (
	ErrNoLogin    = errors.New("icerbox: no IcerBox login is stored")
	ErrNotPremium = errors.New("icerbox: the login has no premium, and IcerBox gives files to premium accounts only")
	ErrTraffic    = errors.New("icerbox: the account has no traffic left")
	ErrGone       = errors.New("icerbox: the file has been deleted or never existed")
	// errCaptchaRefused is the API asking for its captcha again right after
	// taking an answer.
	errCaptchaRefused = errors.New("icerbox: the answer to the captcha was not accepted")
	// errExpired is a token the API does not take.
	errExpired = errors.New("icerbox: IcerBox no longer takes the session")
)

// LoginError is IcerBox turning the login down.
type LoginError = ownlogin.LoginError

// Account is what IcerBox says about a login.
type Account = ownlogin.Account

// Ask has a captcha answered.
type Ask func(hoster.Captcha) (string, error)

// APIError is an answer of the API nothing else here explains.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("icerbox: %s (status %d)", e.Message, e.Status) }

// Client speaks to IcerBox's API.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient asks site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

// File is what files?ids= says about one file.
type File struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Status string `json:"status"`
}

// Active reports whether the file is there to download.
func (f File) Active() bool { return strings.EqualFold(f.Status, "active") }

// Files reads what the API knows about up to maxBatch ids, which needs no
// login. An id the API does not know is missing from the map.
func (c *Client) Files(ctx context.Context, ids []string) (map[string]File, error) {
	var out struct {
		Data []File `json:"data"`
	}
	if _, err := c.call(ctx, http.MethodGet, "files?"+url.Values{"ids": {strings.Join(ids, ",")}}.Encode(), "", nil, &out); err != nil {
		return nil, err
	}
	files := make(map[string]File, len(out.Data))
	for _, f := range out.Data {
		files[f.ID] = f
	}
	return files, nil
}

// Login signs the login in and reads its account, returning the token the
// other calls go with. A reCAPTCHA the API asks for goes to ask, once, and
// turns the login down where ask is nil.
func (c *Client) Login(ctx context.Context, email, password string, ask Ask) (string, Account, error) {
	form := url.Values{"email": {email}, "password": {password}}
	var out struct {
		Token string `json:"token"`
	}
	status, err := c.call(ctx, http.MethodPost, "auth/login", "", form, &out)
	if status == http.StatusTooManyRequests {
		if ask == nil {
			return "", Account{}, &LoginError{Captcha: true, Msg: "icerbox: IcerBox asks for a captcha at sign-in and nobody answered it, so sign in once on icerbox.com and switch the login off and on again"}
		}
		answer, aerr := ask(hoster.Captcha{Kind: hoster.Recaptcha, SiteKey: loginKey, PageURL: c.site + "/login"})
		if aerr != nil {
			return "", Account{}, fmt.Errorf("icerbox: %w", aerr)
		}
		form.Set("g-recaptcha-response", answer)
		if status, err = c.call(ctx, http.MethodPost, "auth/login", "", form, &out); status == http.StatusTooManyRequests || status == http.StatusUnprocessableEntity {
			return "", Account{}, errCaptchaRefused
		}
	}
	switch {
	case status == http.StatusUnauthorized:
		return "", Account{}, &LoginError{Msg: "icerbox: IcerBox turned the login down, so check the email address and password"}
	case err != nil:
		return "", Account{}, err
	case out.Token == "":
		return "", Account{}, errors.New("icerbox: the sign-in was answered without a token")
	}
	a, err := c.Account(ctx, out.Token)
	return out.Token, a, err
}

// Account reads the account behind token.
func (c *Client) Account(ctx context.Context, token string) (Account, error) {
	var out struct {
		Data struct {
			HasPremium bool `json:"has_premium"`
			Premium    struct {
				Date string `json:"date"`
			} `json:"premium"`
			Package struct {
				Bandwidth int64 `json:"bandwidth"`
				Volume    int64 `json:"volume"`
			} `json:"package"`
			Downloaded      int64 `json:"downloaded"`
			DownloadedToday int64 `json:"downloaded_today"`
		} `json:"data"`
	}
	status, err := c.call(ctx, http.MethodGet, "user/account", token, nil, &out)
	if status == http.StatusUnauthorized {
		return Account{}, errExpired
	}
	if err != nil {
		return Account{}, err
	}
	d := out.Data
	a := Account{Premium: d.HasPremium}
	if !a.Premium {
		return a, nil
	}
	// The microseconds the date comes with are left out, as JDownloader's
	// plugin leaves them out.
	if date, _, _ := strings.Cut(d.Premium.Date, "."); date != "" {
		end, perr := time.Parse(time.DateTime, date)
		if perr != nil {
			return Account{}, fmt.Errorf("icerbox: the end of premium %q does not read: %w", d.Premium.Date, perr)
		}
		a.Expiry = end.UTC()
	}
	// bandwidth is what the package allows in all, volume what it allows a
	// day, and the smaller remainder of the two is what can be fetched.
	if d.Package.Volume > 0 {
		a.TrafficMax = d.Package.Volume
		a.TrafficLeft = d.Package.Volume - d.DownloadedToday
		a.TrafficKnown = true
	}
	if d.Package.Bandwidth > 0 {
		left := d.Package.Bandwidth - d.Downloaded
		if !a.TrafficKnown {
			a.TrafficMax, a.TrafficLeft, a.TrafficKnown = d.Package.Bandwidth, left, true
		}
		a.TrafficLeft = min(a.TrafficLeft, left)
	}
	return a, nil
}

// Link asks for a download ticket for the file id on token. A reCAPTCHA the
// API asks for goes to ask as in Login.
func (c *Client) Link(ctx context.Context, token, id string, ask Ask) (string, error) {
	form := url.Values{"file": {id}}
	var out struct {
		URL string `json:"url"`
	}
	status, err := c.call(ctx, http.MethodPost, "dl/ticket", token, form, &out)
	if status == http.StatusTooManyRequests && ask != nil {
		answer, aerr := ask(hoster.Captcha{Kind: hoster.Recaptcha, SiteKey: downloadKey, PageURL: c.site + "/" + id})
		if aerr != nil {
			return "", fmt.Errorf("icerbox: %w", aerr)
		}
		form.Set("g-recaptcha-response", answer)
		if status, err = c.call(ctx, http.MethodPost, "dl/ticket", token, form, &out); status == http.StatusTooManyRequests {
			return "", errCaptchaRefused
		}
	}
	var api *APIError
	switch {
	case status == http.StatusUnauthorized:
		return "", errExpired
	case status == http.StatusNotFound:
		return "", ErrGone
	case errors.As(err, &api) && strings.Contains(strings.ToLower(api.Message), "bandwidth"):
		return "", ErrTraffic
	case err != nil:
		return "", err
	case out.URL == "":
		return "", errors.New("icerbox: the download ticket came without a link")
	}
	return out.URL, nil
}

// call asks the API, with token as its bearer where it is set, and decodes
// a successful answer into out. It returns the HTTP status, which is how the
// API says what went wrong.
func (c *Client) call(ctx context.Context, method, path, token string, form url.Values, out any) (int, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, c.site+"/api/v1/"+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, fmt.Errorf("icerbox: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, fmt.Errorf("icerbox: %w", httpx.StripURL(err))
	}
	what, _, _ := strings.Cut(path, "?")
	if resp.StatusCode != http.StatusOK {
		var refusal struct {
			Message string `json:"message"`
		}
		json.Unmarshal(raw, &refusal)
		if refusal.Message == "" {
			refusal.Message = what + ": " + http.StatusText(resp.StatusCode)
		}
		return resp.StatusCode, &APIError{Status: resp.StatusCode, Message: refusal.Message}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return resp.StatusCode, fmt.Errorf("icerbox: the answer to %s does not read: %w", what, err)
	}
	return resp.StatusCode, nil
}
