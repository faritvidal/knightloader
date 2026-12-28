package debrid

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

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// ESoubory speaks the API at esoubory.cz/api, which has no public
// documentation. Calls and error words follow JDownloader's EsouboryCz.java.
// The API reads its parameters from the query string only, the login and the
// token included, so every error leaves the URL out.
type ESoubory struct {
	user string
	pass string
	base string
	hc   *http.Client

	// mu guards token and is held across a login, so parallel unlocks wait
	// for one login instead of each sending their own.
	mu    loginLock
	token string
}

func NewESoubory(user, pass string) *ESoubory {
	return &ESoubory{
		user: user,
		pass: pass,
		base: "https://www.esoubory.cz/api",
		hc:   httpx.New(httpx.Options{Class: httpx.ClassDebrid, Internet: true, Timeout: 30 * time.Second}),
		mu:   newLoginLock(),
	}
}

func (*ESoubory) ID() string    { return "esoubory" }
func (*ESoubory) Label() string { return "eSoubory" }

// esouboryRefusal is an answer whose error field is set.
type esouboryRefusal struct {
	path string
	code string
}

func (e *esouboryRefusal) Error() string {
	var why string
	switch e.code {
	case "login-failed", "invalid-email":
		why = "the email or password was refused"
	case "invalid-api-access":
		why = "the session token was refused"
	case "not-enough-credits":
		why = "the account has no credit left"
	case "invalid-file-url":
		why = "the file was not found, so the link is probably dead"
	case "invalid-file":
		why = "eSoubory does not take this as a file link"
	default:
		why = "refused with " + e.code
	}
	return "esoubory " + e.path + ": " + why
}

// call sends a GET to path with q and returns the data of a successful
// answer. Refusals come as HTTP 400 with the same JSON body.
func (s *ESoubory) call(ctx context.Context, path string, q url.Values) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("esoubory %s: %w", path, httpx.StripURL(err))
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("esoubory %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("esoubory %s: %w", path, httpx.StripURL(err))
	}
	var env struct {
		Error string          `json:"error"`
		Data  json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return nil, fmt.Errorf("esoubory %s: unreadable answer (%s)", path, resp.Status)
	}
	if code := strings.TrimSpace(env.Error); code != "" {
		return nil, &esouboryRefusal{path: path, code: code}
	}
	return env.Data, nil
}

// loginLocked trades the email and password for a token. s.mu must be held.
func (s *ESoubory) loginLocked(ctx context.Context) error {
	s.token = ""
	if s.user == "" || s.pass == "" {
		return errors.New("esoubory: an email and a password are required")
	}
	data, err := s.call(ctx, "/login", url.Values{"email": {s.user}, "password": {s.pass}})
	if err != nil {
		return err
	}
	var got struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(data, &got)
	if got.Token == "" {
		return errors.New("esoubory /login: answered without a token")
	}
	s.token = got.Token
	return nil
}

// session returns the cached token, logging in first when there is none or
// when it equals stale, the token a call just had refused.
func (s *ESoubory) session(ctx context.Context, stale string) (string, error) {
	if err := s.mu.lock(ctx); err != nil {
		return "", err
	}
	defer s.mu.unlock()
	if s.token != "" && s.token != stale {
		return s.token, nil
	}
	if err := s.loginLocked(ctx); err != nil {
		return "", err
	}
	return s.token, nil
}

// authed sends a call with the session token, logging in again once when the
// token is refused.
func (s *ESoubory) authed(ctx context.Context, path string, q url.Values) (json.RawMessage, error) {
	token, err := s.session(ctx, "")
	if err != nil {
		return nil, err
	}
	with := func(token string) url.Values {
		v := url.Values{"token": {token}}
		for k, vals := range q {
			v[k] = vals
		}
		return v
	}
	data, err := s.call(ctx, path, with(token))
	var r *esouboryRefusal
	if !errors.As(err, &r) || r.code != "invalid-api-access" {
		return data, err
	}
	if token, err = s.session(ctx, token); err != nil {
		return nil, err
	}
	return s.call(ctx, path, with(token))
}

// Authenticate logs in afresh. It is exported for the credential check, since
// the host list answers without a login.
func (s *ESoubory) Authenticate(ctx context.Context) error {
	if err := s.mu.lock(ctx); err != nil {
		return err
	}
	defer s.mu.unlock()
	return s.loginLocked(ctx)
}

// Hosts reads /list, which names each hoster by its site's address, separated
// by semicolons.
func (s *ESoubory) Hosts(ctx context.Context) (map[string]bool, error) {
	data, err := s.call(ctx, "/list", url.Values{})
	if err != nil {
		return nil, err
	}
	var got struct {
		List string `json:"list"`
	}
	_ = json.Unmarshal(data, &got)
	set := map[string]bool{}
	for _, site := range strings.Split(got.List, ";") {
		site = strings.TrimSpace(site)
		if !strings.Contains(site, "://") {
			site = "https://" + site
		}
		u, err := url.Parse(site)
		if err != nil {
			continue
		}
		if d := NormalizeHost(strings.ToLower(u.Hostname())); strings.Contains(d, ".") {
			set[d] = true
		}
	}
	if len(set) == 0 {
		return nil, errors.New("esoubory /list: named no hosts")
	}
	return set, nil
}

// Unlock asks /filelink for the download link.
func (s *ESoubory) Unlock(ctx context.Context, link string) (Direct, error) {
	data, err := s.authed(ctx, "/filelink", url.Values{"url": {link}})
	if err != nil {
		return Direct{}, err
	}
	var got struct {
		Link string `json:"link"`
	}
	_ = json.Unmarshal(data, &got)
	if !strings.HasPrefix(got.Link, "http") {
		return Direct{}, errors.New("esoubory /filelink: no direct link returned")
	}
	return Direct{URL: got.Link}, nil
}

// Account reads /accountinfo. eSoubory sells credit, counted in megabytes,
// rather than time: an account with credit left downloads like a premium one,
// one without reads as free. The credit has no ceiling to set it against, so
// Traffic stays empty.
func (s *ESoubory) Account(ctx context.Context) (AccountInfo, error) {
	data, err := s.authed(ctx, "/accountinfo", url.Values{})
	if err != nil {
		return AccountInfo{}, err
	}
	var got struct {
		Credit json.RawMessage `json:"credit"`
	}
	_ = json.Unmarshal(data, &got)
	if looseInt(got.Credit) <= 0 {
		return AccountInfo{Tier: "free"}, nil
	}
	return AccountInfo{Tier: "premium"}, nil
}
