package extmatrix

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

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// DefaultSite is where ExtMatrix's pages and the JSON its script reads
// answer, and DefaultAPI where its documented API does.
const (
	DefaultSite = "https://www.extmatrix.com"
	DefaultAPI  = "https://api.extmatrix.com"
)

// siteKey is the Turnstile key the site's pages carry as
// PUBLIC_TURNSTILE_SITE_KEY.
const siteKey = "0x4AAAAAAFJ5UTqieM77S3Qo"

// maxAnswer caps how much of an answer is read. The link checker's answer
// for a thousand links stays well below it.
const maxAnswer = 4 << 20

// maxTries is how often one unlock starts over on a fresh ticket after the
// site turned the captcha's answer or the ticket down.
const maxTries = 3

// limitWait is the pause after the address used up its free downloads when
// the site does not say for how long, and unavailableWait the pause for a
// file the site cannot serve for the moment.
const (
	limitWait       = time.Hour
	unavailableWait = 30 * time.Minute
)

// ErrPostLink is a free link the site hands out as a form to post, which the
// engine cannot follow.
var ErrPostLink = errors.New("extmatrix: the site hands this download out as a form to post, which KnightLoader cannot pass on")

// Client asks ExtMatrix about files and for their download links.
type Client struct {
	hc   *http.Client
	site string
	api  string

	// Key returns the API key of the stored ExtMatrix login, "" for none.
	Key func() string
	// Sleep sits out the countdown before a free download.
	Sleep func(ctx context.Context, d time.Duration) error
}

// NewClient talks to site and api, DefaultSite and DefaultAPI outside tests,
// through hc.
func NewClient(site, api string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/"), api: strings.TrimSuffix(api, "/"), Sleep: hoster.Sleep}
}

func (c *Client) key() string {
	if c.Key == nil {
		return ""
	}
	return c.Key()
}

// number is a count the site may write as a number or as a string.
type number int64

func (n *number) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	*n = number(v)
	return err
}

// The field names of the link checker, the download ticket and the link are
// the ones the site's script reads. ExtMatrix documents none of them.
type checked struct {
	Status string `json:"status"`
	FileID string `json:"fileId"`
	Name   string `json:"name"`
	Size   number `json:"size"`
}

type ticket struct {
	File struct {
		Name              string `json:"name"`
		Size              number `json:"size"`
		PremiumOnly       bool   `json:"premiumOnly"`
		PremiumOnlyReason string `json:"premiumOnlyReason"`
		Unavailable       bool   `json:"unavailable"`
	} `json:"file"`
	Free *struct {
		Ticket       string `json:"ticket"`
		WaitSeconds  number `json:"waitSeconds"`
		RetryAfter   number `json:"retryAfter"`
		LimitReached bool   `json:"limitReached"`
	} `json:"free"`
}

type issued struct {
	URL    string `json:"url"`
	Method string `json:"method"`
}

// apiError is the site turning a request down, by a code and a message in
// the visitor's language.
type apiError struct {
	Status  int
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Details details `json:"details"`
}

type details struct {
	RetryAfter number `json:"retryAfter"`
}

func (e *apiError) Error() string {
	return fmt.Sprintf("extmatrix: the site answered %d (%s)", e.Status, e.Code)
}

// call sends body as JSON to path on the site, or asks with GET when body is
// nil, and decodes a successful answer into out. A refusal comes back as
// *apiError.
func (c *Client) call(ctx context.Context, hc *http.Client, path string, body, out any) error {
	method, payload := http.MethodGet, io.Reader(nil)
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		method, payload = http.MethodPost, bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.site+path, payload)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "en")
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("extmatrix: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("extmatrix: %w", httpx.StripURL(err))
	}
	if resp.StatusCode/100 != 2 {
		var refusal struct {
			Error *apiError `json:"error"`
		}
		if json.Unmarshal(raw, &refusal) != nil || refusal.Error == nil {
			return &apiError{Status: resp.StatusCode, Code: http.StatusText(resp.StatusCode)}
		}
		refusal.Error.Status = resp.StatusCode
		return refusal.Error
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("extmatrix: the answer to %s does not read: %w", path, err)
	}
	return nil
}

// check asks the link checker about links and returns its verdicts by file
// id.
func (c *Client) check(ctx context.Context, links []string) (map[string]checked, error) {
	var out struct {
		Items []checked `json:"items"`
	}
	if err := c.call(ctx, c.hc, "/v2/api/files/check-links", map[string]string{"urls": strings.Join(links, "\n")}, &out); err != nil {
		return nil, err
	}
	m := map[string]checked{}
	for _, it := range out.Items {
		if it.FileID != "" {
			m[it.FileID] = it
		}
	}
	return m, nil
}

var _ hoster.AskingUnlocker = (*Client)(nil)

// Unlock is UnlockAsking with nobody to answer the Turnstile check.
func (c *Client) Unlock(ctx context.Context, raw, password string) (hoster.Link, error) {
	return c.UnlockAsking(ctx, raw, password, func(context.Context, hoster.Captcha) (string, error) {
		return "", hoster.ErrNoAnswer
	})
}

// UnlockAsking asks the API for the link with a stored key, and goes the free
// way otherwise. The API answers a wrong key, an account without premium and
// a missing file alike with nothing, so the free way also runs after such an
// answer and fails with the reason the site gives it.
func (c *Client) UnlockAsking(ctx context.Context, raw, _ string, ask func(context.Context, hoster.Captcha) (string, error)) (hoster.Link, error) {
	id := fileID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("extmatrix: %s is not a link to a file", raw)
	}
	if key := c.key(); key != "" {
		link, err := c.premium(ctx, key, id)
		if err != nil || link != "" {
			return hoster.Link{URL: link, Conns: maxConns}, err
		}
	}
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar
	for try := 1; try <= maxTries; try++ {
		l, again, err := c.free(ctx, &hc, id, ask)
		if again == "" {
			return l, err
		}
		if try == maxTries && again == "captcha" {
			return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonCaptcha, Msg: "extmatrix: the answer to the captcha was not accepted"}
		}
	}
	return hoster.Link{}, errors.New("extmatrix: the site kept turning the download ticket down")
}

// premium asks the API for the file's link, "" for an empty answer.
func (c *Client) premium(ctx context.Context, key, id string) (string, error) {
	q := url.Values{"api_key": {key}, "file_id": {id}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+"/download?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", fmt.Errorf("extmatrix: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return "", fmt.Errorf("extmatrix: %w", httpx.StripURL(err))
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("extmatrix: the API answered %d", resp.StatusCode)
	}
	link := strings.TrimSpace(string(b))
	if link != "" && !strings.HasPrefix(link, "http://") && !strings.HasPrefix(link, "https://") {
		return "", errors.New("extmatrix: the API answered with something that is not a link")
	}
	return link, nil
}

// free fetches a ticket, sits out its countdown, has ask answer the
// Turnstile check and trades both for the link. again is "captcha" or
// "ticket" when the site turned that down and a fresh ticket may get through.
func (c *Client) free(ctx context.Context, hc *http.Client, id string, ask func(context.Context, hoster.Captcha) (string, error)) (l hoster.Link, again string, err error) {
	var t ticket
	if err := c.call(ctx, hc, "/v2/api/download/"+id, nil, &t); err != nil {
		return l, "", refusal(err)
	}
	switch {
	case t.File.PremiumOnly:
		msg := "extmatrix: the owner keeps this file for premium accounts"
		if t.File.PremiumOnlyReason != "" {
			msg += " (" + t.File.PremiumOnlyReason + ")"
		}
		return l, "", &hoster.Refusal{Reason: core.ReasonAuth, Msg: msg}
	case t.File.Unavailable:
		return l, "", &hoster.WaitError{Wait: unavailableWait, Why: "ExtMatrix cannot serve this file at the moment", Reason: core.ReasonUnavailable}
	case t.Free == nil:
		return l, "", errors.New("extmatrix: the site offers this file no free download")
	case t.Free.LimitReached:
		return l, "", limited(time.Duration(t.Free.RetryAfter) * time.Second)
	case t.Free.Ticket == "":
		return l, "", errors.New("extmatrix: the site answered without a download ticket")
	}
	if err := c.Sleep(ctx, time.Duration(t.Free.WaitSeconds)*time.Second); err != nil {
		return l, "", err
	}
	answer, err := ask(ctx, hoster.Captcha{Kind: hoster.Turnstile, SiteKey: siteKey, PageURL: "https://" + site + "/v2/files/" + id})
	if err != nil {
		return l, "", fmt.Errorf("extmatrix: %w", err)
	}
	var out issued
	err = c.call(ctx, hc, "/v2/api/download/"+id+"/link", map[string]string{"ticket": t.Free.Ticket, "captchaToken": answer}, &out)
	var refused *apiError
	if errors.As(err, &refused) {
		switch refused.Code {
		case "captcha_invalid", "captcha_required":
			return l, "captcha", nil
		case "ticket_invalid", "ticket_expired", "ticket_used":
			return l, "ticket", nil
		}
	}
	switch {
	case err != nil:
		return l, "", refusal(err)
	case strings.EqualFold(out.Method, http.MethodPost):
		return l, "", ErrPostLink
	case !strings.HasPrefix(out.URL, "http"):
		return l, "", errors.New("extmatrix: the site answered without a download link")
	}
	l = hoster.Link{URL: out.URL, Conns: maxConns, Name: t.File.Name, Size: int64(t.File.Size)}
	if u, err := url.Parse(out.URL); err == nil {
		var cookies []string
		for _, ck := range hc.Jar.Cookies(u) {
			cookies = append(cookies, ck.Name+"="+ck.Value)
		}
		if len(cookies) > 0 {
			l.Headers = map[string]string{"Cookie": strings.Join(cookies, "; ")}
		}
	}
	return l, "", nil
}

// refusal reads what the site's refusal means for the download.
func refusal(err error) error {
	var a *apiError
	if !errors.As(err, &a) {
		return err
	}
	switch a.Code {
	case "file_not_found":
		return hoster.Gone("extmatrix")
	case "free_limit_reached":
		return limited(time.Duration(a.Details.RetryAfter) * time.Second)
	case "wait_required":
		return &hoster.WaitError{Wait: max(time.Duration(a.Details.RetryAfter)*time.Second, time.Second), Why: "ExtMatrix asks for a pause before the next free download", Reason: core.ReasonLimit}
	}
	return err
}

func limited(wait time.Duration) error {
	if wait <= 0 {
		wait = limitWait
	}
	return &hoster.WaitError{Wait: wait, Why: "ExtMatrix's free downloads for this address are used up", Reason: core.ReasonLimit}
}
