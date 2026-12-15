package depositfiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// The fields of a sign-in's data (token, mode, gold_expired), the call
// download/file with its download_url, and the words FileDoesNotExist,
// ConnectionLimitHasBeenExhaustedForYourIP and FileIsPasswordProtected come
// from JDownloader's DepositFiles plugin, since only a login shows them. The
// envelope, LoginInvalid, CaptchaRequired, CaptchaInvalid and the Turnstile
// the sign-in form sends were seen on the site.

// DefaultSite is where the API answers.
const DefaultSite = "https://dfiles.com"

// maxBody caps how much of an answer is read. An answer is under a kilobyte.
const maxBody = 1 << 20

// turnstileKey is the key of the Turnstile the site's sign-in form shows
// once the API asks for a captcha.
const turnstileKey = "0x4AAAAAABpm3gTLyzhq7c8b"

// The answers that settle a download, whoever tries again.
var (
	ErrNoLogin    = errors.New("depositfiles: no DepositFiles login is stored")
	ErrNotPremium = errors.New("depositfiles: the login has no gold, and KnightLoader downloads DepositFiles only on gold, leaving free downloads to JDownloader")
	ErrPassword   = errors.New("depositfiles: the file is locked with a password, which KnightLoader's DepositFiles client does not send")
	// errCaptchaRefused is the API turning the Turnstile's answer down.
	errCaptchaRefused = errors.New("depositfiles: the answer to the captcha was not accepted")
	// errExpired is a token the client holds no account for.
	errExpired = errors.New("depositfiles: the session has ended")
)

// LoginError is DepositFiles turning the login down.
type LoginError = ownlogin.LoginError

// Account is what DepositFiles says about a login.
type Account = ownlogin.Account

// Ask has a captcha answered.
type Ask func(hoster.Captcha) (string, error)

// APIError is an answer of the API nothing else here explains, in
// DepositFiles' own words.
type APIError struct {
	Status int
	Word   string
	Code   int
}

func (e *APIError) Error() string {
	if e.Word == "" {
		return fmt.Sprintf("depositfiles: the API turned the request down without a reason (status %d, error %d)", e.Status, e.Code)
	}
	return fmt.Sprintf("depositfiles: %s (status %d, error %d)", e.Word, e.Status, e.Code)
}

// Client speaks to the API under dfiles.com/api.
type Client struct {
	hc   *http.Client
	site string

	// The API has no call that reads an account back from its token, so
	// the account a sign-in answered with is kept for the token.
	mu      sync.Mutex
	token   string
	account Account
}

// NewClient asks site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

// Login signs the login in and reads its account, returning the token the
// download calls go with. A Turnstile the API asks for goes to ask, once,
// and turns the login down where ask is nil.
func (c *Client) Login(ctx context.Context, login, password string, ask Ask) (string, Account, error) {
	form := url.Values{"login": {login}, "password": {password}}
	var data struct {
		Token   string `json:"token"`
		Mode    string `json:"mode"`
		Expires string `json:"gold_expired"`
	}
	err := c.call(ctx, http.MethodPost, "user/login", form, &data)
	if errors.Is(err, errCaptchaNeeded) {
		if ask == nil {
			return "", Account{}, &LoginError{Captcha: true, Msg: "depositfiles: DepositFiles asks for a captcha at sign-in and nobody answered it, so sign in once on dfiles.com and switch the login off and on again"}
		}
		answer, aerr := ask(hoster.Captcha{Kind: hoster.Turnstile, SiteKey: turnstileKey, PageURL: c.site + "/login.php"})
		if aerr != nil {
			return "", Account{}, fmt.Errorf("depositfiles: %w", aerr)
		}
		form.Set("cf-turnstile-response", answer)
		err = c.call(ctx, http.MethodPost, "user/login", form, &data)
		if errors.Is(err, errCaptchaNeeded) {
			err = errCaptchaRefused
		}
	}
	if err != nil {
		return "", Account{}, err
	}
	if data.Token == "" {
		return "", Account{}, errors.New("depositfiles: the sign-in was answered without a token")
	}
	a := Account{}
	if strings.EqualFold(data.Mode, "gold") {
		end, err := time.Parse(time.DateTime, data.Expires)
		if err != nil {
			return "", Account{}, fmt.Errorf("depositfiles: the end of gold %q does not read: %w", data.Expires, err)
		}
		a.Expiry = end.UTC()
		a.Premium = a.Expiry.After(time.Now())
	}
	c.mu.Lock()
	c.token, c.account = data.Token, a
	c.mu.Unlock()
	return data.Token, a, nil
}

// Account is the account the sign-in that opened token answered with.
func (c *Client) Account(_ context.Context, token string) (Account, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if token == "" || token != c.token {
		return Account{}, errExpired
	}
	return c.account, nil
}

// Link asks for the download link of the file id on the session token.
func (c *Client) Link(ctx context.Context, token, id string) (string, error) {
	var data struct {
		URL  string `json:"download_url"`
		Mode string `json:"mode"`
	}
	if err := c.call(ctx, http.MethodGet, "download/file", url.Values{"token": {token}, "file_id": {id}}, &data); err != nil {
		return "", err
	}
	if data.URL == "" {
		if strings.EqualFold(data.Mode, "guest") {
			return "", errExpired
		}
		return "", errors.New("depositfiles: the download was answered without a link")
	}
	return data.URL, nil
}

// errCaptchaNeeded is the API asking for the sign-in form's captcha.
var errCaptchaNeeded = errors.New("depositfiles: DepositFiles asks for a captcha")

// call asks an API method, posting the form or sending it in the query, and
// decodes the answer's data into out. A query can carry the token, so no
// error quotes the URL.
func (c *Client) call(ctx context.Context, method, path string, form url.Values, out any) error {
	target := c.site + "/api/" + path
	var body io.Reader
	if method == http.MethodGet {
		target += "?" + form.Encode()
	} else {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return httpx.StripURL(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("depositfiles: %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return fmt.Errorf("depositfiles: %s: %w", path, httpx.StripURL(err))
	}
	var env struct {
		Status    string          `json:"status"`
		Error     string          `json:"error"`
		ErrorCode int             `json:"error_code"`
		Data      json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		if resp.StatusCode != http.StatusOK {
			return &APIError{Status: resp.StatusCode, Word: http.StatusText(resp.StatusCode)}
		}
		return fmt.Errorf("depositfiles: %s answered with something that is not JSON", path)
	}
	if !strings.EqualFold(env.Status, "OK") {
		return classify(resp.StatusCode, env.Error, env.ErrorCode)
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("depositfiles: the answer to %s does not read: %w", path, err)
	}
	return nil
}

// classify reads a refusal by its word.
func classify(status int, word string, code int) error {
	switch word {
	case "LoginInvalid":
		return &LoginError{Msg: "depositfiles: DepositFiles turned the login down, so check the login name and password"}
	case "CaptchaRequired":
		return errCaptchaNeeded
	case "CaptchaInvalid":
		return errCaptchaRefused
	case "FileDoesNotExist":
		return hoster.Gone("depositfiles")
	case "FileIsPasswordProtected", "FilePasswordIsIncorrect":
		return ErrPassword
	case "ConnectionLimitHasBeenExhaustedForYourIP":
		return &ownlogin.PauseError{Wait: 30 * time.Minute, Msg: "depositfiles: DepositFiles takes no more downloads from this address for now"}
	}
	return &APIError{Status: status, Word: word, Code: code}
}
