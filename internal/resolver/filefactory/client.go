package filefactory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

const (
	// DefaultSite is where the pages and the download API answer, and
	// DefaultBackend the Convex deployment that holds the accounts.
	DefaultSite    = "https://www.filefactory.com"
	DefaultBackend = "https://convex-ulta.filefactory.com"
)

// maxAnswer caps how much of a page or an answer is read. A file page is
// about 110 KB.
const maxAnswer = 4 << 20

// sessionCookie carries the signed-in session on the site's own pages.
const sessionCookie = "__Host-__convexAuthJWT"

// The answers that settle a download, whoever tries again.
var (
	ErrGone        = hoster.Gone("filefactory")
	ErrNoLogin     = errors.New("filefactory: no FileFactory login is stored")
	ErrNotPremium  = errors.New("filefactory: the login has no premium, so its downloads go out for free")
	ErrPremiumOnly = errors.New("filefactory: the owner keeps this file for premium accounts")
	ErrPassword    = errors.New("filefactory: the file is locked with a password, which KnightLoader cannot enter at FileFactory")
	// errSession is a session that has expired or was signed out.
	errSession = errors.New("filefactory: the session has ended")
)

// LoginError is FileFactory turning the login down.
type LoginError = ownlogin.LoginError

var errRefused = &LoginError{Msg: "filefactory: FileFactory turned the login down, so check the email address and password"}

// APIError is an answer of the site nothing else here explains, in its own
// words.
type APIError struct {
	HTTP int
	Code string
	Msg  string
}

func (e *APIError) Error() string {
	msg := e.Msg
	if msg == "" {
		msg = http.StatusText(e.HTTP)
	}
	if e.Code != "" {
		return fmt.Sprintf("filefactory: %s (status %d, code %s)", msg, e.HTTP, e.Code)
	}
	return fmt.Sprintf("filefactory: %s (status %d)", msg, e.HTTP)
}

// Client reads FileFactory's pages and asks its download API and backend.
type Client struct {
	hc      *http.Client
	site    string
	backend string
}

// NewClient asks site and backend, DefaultSite and DefaultBackend outside
// tests, through hc.
func NewClient(site, backend string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/"), backend: strings.TrimSuffix(backend, "/")}
}

// Page is what a file page says about its file and the visitor.
type Page struct {
	Name string
	Size int64
	// Token is what the download API takes the download with.
	Token string
	// PremiumOnly is a file the visitor may not download without premium,
	// Password one locked with a password.
	PremiumOnly, Password bool
	// Premium is the page taking the visitor for a premium member.
	Premium bool
}

// flightPattern is one piece of the data the page renders from, which the
// page hands its script as a string.
var flightPattern = regexp.MustCompile(`self\.__next_f\.push\(\[1,("(?:[^"\\]|\\.)*")\]\)`)

// deadPattern names the page shown for a file that is gone, which changes its
// dress with the season.
var deadPattern = regexp.MustCompile(`"DeadLink[A-Za-z]*Page"`)

// flag is a yes or no of the page, which writes a value it leaves out as
// "$undefined".
type flag bool

func (f *flag) UnmarshalJSON(b []byte) error {
	*f = string(b) == "true"
	return nil
}

// count is a number of the page, 0 where it writes none.
type count int64

func (n *count) UnmarshalJSON(b []byte) error {
	var v float64
	if json.Unmarshal(b, &v) == nil {
		*n = count(v)
	}
	return nil
}

type pageProps struct {
	File *struct {
		Name     string `json:"disp_filename"`
		Size     count  `json:"size"`
		ViewHash string `json:"viewhash"`
	} `json:"file"`
	RequestToken     string          `json:"requestToken"`
	RequiresPassword flag            `json:"requiresPassword"`
	RequiresPremium  flag            `json:"requiresPremium"`
	UserIsPremium    flag            `json:"userIsPremium"`
	ErrorData        json.RawMessage `json:"errorData"`
}

// pageErrorData is the error a page renders in place of the download.
type pageErrorData struct {
	Code    json.RawMessage `json:"errorCode"`
	Message string          `json:"message"`
}

// readPage reads what the file page of id renders from: the props of its
// download view, which start with the file.
func readPage(body, id string) (Page, error) {
	var flight strings.Builder
	for _, m := range flightPattern.FindAllStringSubmatch(body, -1) {
		var s string
		if json.Unmarshal([]byte(m[1]), &s) == nil {
			flight.WriteString(s)
		}
	}
	data := flight.String()
	at := strings.Index(data, `{"file":{`)
	if at < 0 {
		if deadPattern.MatchString(data) {
			return Page{}, ErrGone
		}
		return Page{}, errors.New("filefactory: the file page came in a shape KnightLoader does not read")
	}
	var props pageProps
	if err := json.NewDecoder(strings.NewReader(data[at:])).Decode(&props); err != nil || props.File == nil {
		return Page{}, errors.New("filefactory: the file page came in a shape KnightLoader does not read")
	}
	var failed pageErrorData
	if bytes.HasPrefix(props.ErrorData, []byte("{")) && json.Unmarshal(props.ErrorData, &failed) == nil {
		return Page{}, pageError(strings.Trim(string(failed.Code), `"`), failed.Message)
	}
	if !strings.EqualFold(props.File.ViewHash, id) {
		return Page{}, ErrGone
	}
	return Page{
		Name: props.File.Name, Size: int64(props.File.Size), Token: props.RequestToken,
		PremiumOnly: bool(props.RequiresPremium && !props.UserIsPremium), Password: bool(props.RequiresPassword),
		Premium: bool(props.UserIsPremium),
	}, nil
}

// pageError reads the error a page renders in place of the download, by the
// codes JDownloader's plugin knows.
func pageError(code, msg string) error {
	switch code {
	case "251", "252", "300", "325", "FILE_NOT_FOUND":
		return ErrGone
	case "258":
		return ErrPremiumOnly
	case "257":
		return &hoster.WaitError{Wait: 10 * time.Minute, Why: "FileFactory's servers are too busy", Reason: core.ReasonUnavailable}
	}
	return &APIError{HTTP: http.StatusOK, Code: code, Msg: msg}
}

// Page reads the file page of id, as the session of token sees it, "" for
// none.
func (c *Client) Page(ctx context.Context, id, token string) (Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.site+"/file/"+id, nil)
	if err != nil {
		return Page{}, err
	}
	if token != "" {
		req.Header.Set("Cookie", sessionCookie+"="+token)
	}
	body, status, err := c.read(req)
	switch {
	case err != nil:
		return Page{}, err
	case status == http.StatusNotFound || status == http.StatusGone:
		return Page{}, ErrGone
	case status != http.StatusOK:
		return Page{}, &APIError{HTTP: status}
	}
	return readPage(string(body), id)
}

// Link is what the download API hands out for a file: the download link, or
// the countdown to sit out first and the ticket to come back with.
type Link struct {
	URL    string
	Wait   time.Duration
	Ticket string
}

// Initiate asks the download API for the file id with the page's token,
// premium or free, on the session of sessionToken, "" for none. ticket is the
// one a countdown came with, "" before it.
func (c *Client) Initiate(ctx context.Context, id, pageToken, sessionToken string, premium bool, ticket string) (Link, error) {
	kind := "free"
	if premium {
		kind = "premium"
	}
	ask := map[string]string{"hash": id, "token": pageToken, "type": kind}
	if ticket != "" {
		ask["waitTicket"] = ticket
	}
	payload, _ := json.Marshal(ask)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.site+"/api/download/initiate", bytes.NewReader(payload))
	if err != nil {
		return Link{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", c.site)
	req.Header.Set("Referer", c.site+"/file/"+id)
	if sessionToken != "" {
		req.Header.Set("Cookie", sessionCookie+"="+sessionToken)
	}
	body, status, err := c.read(req)
	if err != nil {
		return Link{}, err
	}
	var out struct {
		URL         string          `json:"url"`
		DownloadURL string          `json:"downloadUrl"`
		Error       string          `json:"error"`
		Code        json.RawMessage `json:"errorCode"`
		WaitSeconds int             `json:"waitSeconds"`
		WaitTicket  string          `json:"waitTicket"`
	}
	if json.Unmarshal(body, &out) != nil {
		return Link{}, &APIError{HTTP: status, Msg: "the download API answered with something that is not JSON"}
	}
	code := strings.Trim(string(out.Code), `"`)
	switch {
	case status == http.StatusTooEarly && out.WaitTicket != "":
		return Link{Wait: time.Duration(out.WaitSeconds) * time.Second, Ticket: out.WaitTicket}, nil
	case status == http.StatusOK && (out.URL != "" || out.DownloadURL != ""):
		link := out.URL
		if link == "" {
			link = out.DownloadURL
		}
		abs, err := url.Parse(c.site + "/")
		if err != nil {
			return Link{}, err
		}
		ref, err := abs.Parse(link)
		if err != nil {
			return Link{}, fmt.Errorf("filefactory: the download API answered with a link that does not read: %w", err)
		}
		return Link{URL: ref.String()}, nil
	case status == http.StatusNotFound:
		return Link{}, ErrGone
	case status == http.StatusTooManyRequests:
		return Link{}, &ownlogin.PauseError{Wait: time.Hour, Msg: "filefactory: FileFactory has had enough downloads from this address for now"}
	case code != "":
		return Link{}, pageError(code, out.Error)
	}
	return Link{}, &APIError{HTTP: status, Msg: out.Error}
}

// The answer of a successful sign-in and the account fields of users:me
// follow JDownloader's FileFactory plugin. No signed-in answer was at hand
// to check them against.

// Login signs user in and returns the session's token with the account.
func (c *Client) Login(ctx context.Context, user, password string) (string, ownlogin.Account, error) {
	payload, _ := json.Marshal(map[string]any{
		"action": "auth:signIn",
		"args": map[string]any{
			"provider": "password",
			"params":   map[string]string{"email": user, "password": password, "flow": "signIn"},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.site+"/api/auth", bytes.NewReader(payload))
	if err != nil {
		return "", ownlogin.Account{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", c.site)
	req.Header.Set("Referer", c.site+"/signin")
	// The sign-in page sets this once its own check is passed.
	req.Header.Set("Cookie", "recaptcha-verified=true")
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", ownlogin.Account{}, fmt.Errorf("filefactory: signing in: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return "", ownlogin.Account{}, fmt.Errorf("filefactory: signing in: %w", httpx.StripURL(err))
	}
	switch {
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized:
		return "", ownlogin.Account{}, errRefused
	case resp.StatusCode != http.StatusOK:
		return "", ownlogin.Account{}, &APIError{HTTP: resp.StatusCode, Msg: "the sign-in failed"}
	}
	var out struct {
		Token  string `json:"token"`
		Tokens *struct {
			Token string `json:"token"`
		} `json:"tokens"`
	}
	_ = json.Unmarshal(body, &out)
	token := out.Token
	if token == "" && out.Tokens != nil {
		token = out.Tokens.Token
	}
	if token == "" {
		for _, ck := range resp.Cookies() {
			if ck.Name == sessionCookie && ck.Value != "" {
				token = ck.Value
			}
		}
	}
	if token == "" {
		return "", ownlogin.Account{}, errors.New("filefactory: the sign-in was answered without a session")
	}
	acct, err := c.Account(ctx, token)
	return token, acct, err
}

// Account reads the account behind token from the backend.
func (c *Client) Account(ctx context.Context, token string) (ownlogin.Account, error) {
	payload, _ := json.Marshal(map[string]any{"path": "users:me", "args": map[string]any{}, "format": "json"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.backend+"/api/query", bytes.NewReader(payload))
	if err != nil {
		return ownlogin.Account{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	body, status, err := c.read(req)
	switch {
	case err != nil:
		return ownlogin.Account{}, err
	case status == http.StatusUnauthorized:
		return ownlogin.Account{}, errSession
	case status != http.StatusOK:
		return ownlogin.Account{}, &APIError{HTTP: status, Msg: "the account could not be read"}
	}
	var out struct {
		Status string `json:"status"`
		Value  *struct {
			IsPremium      bool     `json:"isPremium"`
			IsLifetime     bool     `json:"isLifetime"`
			LifetimeMember bool     `json:"lifetimeMember"`
			PremiumUntil   *float64 `json:"premiumUntil"`
		} `json:"value"`
		Message string `json:"errorMessage"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return ownlogin.Account{}, fmt.Errorf("filefactory: the account does not read: %w", err)
	}
	if out.Status != "success" {
		return ownlogin.Account{}, &APIError{HTTP: status, Msg: out.Message}
	}
	// A token the backend does not know reads as nobody signed in.
	if out.Value == nil {
		return ownlogin.Account{}, errSession
	}
	v := out.Value
	a := ownlogin.Account{Premium: v.IsPremium || v.IsLifetime || v.LifetimeMember}
	if a.Premium && !v.IsLifetime && !v.LifetimeMember && v.PremiumUntil != nil {
		a.Expiry = time.UnixMilli(int64(*v.PremiumUntil)).UTC()
	}
	return a, nil
}

func (c *Client) read(req *http.Request) ([]byte, int, error) {
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("filefactory: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return nil, 0, fmt.Errorf("filefactory: %w", httpx.StripURL(err))
	}
	return body, resp.StatusCode, nil
}
