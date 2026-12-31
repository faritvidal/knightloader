package debrid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// PremiumTo speaks the premium.to API documented at https://premium.to/API.html.
// Every call carries the API user id and key from the account page as query
// parameters, and every answer is JSON with a code, except getfile.php, which
// serves the file itself or redirects to the server that does.
type PremiumTo struct {
	user string
	key  string
	base string
	hc   *http.Client
}

func NewPremiumTo(user, key string) *PremiumTo {
	hc := httpx.New(httpx.Options{Class: httpx.ClassDebrid, Internet: true, Timeout: 60 * time.Second})
	// getfile.php's redirect is the answer, so it is read rather than
	// followed.
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &PremiumTo{user: user, key: key, base: "https://api.premium.to/api/2", hc: hc}
}

func (*PremiumTo) ID() string    { return "premiumto" }
func (*PremiumTo) Label() string { return "premium.to" }

// premiumtoRefusal is an answer whose code is not 200.
type premiumtoRefusal struct {
	path string
	code int64
	msg  string
}

func (e *premiumtoRefusal) Error() string {
	var why string
	switch e.code {
	case 400:
		why = "the request was refused as invalid"
	case 401:
		why = "the API user id or key was refused"
	case 402:
		why = "premium.to does not support this hoster"
	case 403:
		why = "the account has not enough traffic left"
	case 404:
		why = "the file was not found, so the link is probably dead"
	case 429:
		why = "too many downloads are open on this account"
	case 500:
		why = "premium.to has no premium account for this hoster right now, try again later"
	default:
		why = fmt.Sprintf("refused with code %d", e.code)
	}
	if e.msg != "" {
		why += " (" + e.msg + ")"
	}
	return "premiumto " + e.path + ": " + why
}

// get sends one call. The secrets travel in the query, so no error may carry
// the URL.
func (p *PremiumTo) get(ctx context.Context, path string, q url.Values) (*http.Response, error) {
	if p.user == "" || p.key == "" {
		return nil, errors.New("premiumto: an API user id and an API key are required")
	}
	if q == nil {
		q = url.Values{}
	}
	q.Set("userid", p.user)
	q.Set("apikey", p.key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("premiumto %s: %w", path, httpx.StripURL(err))
	}
	resp, err := p.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("premiumto %s: %w", path, httpx.StripURL(err))
	}
	return resp, nil
}

// premiumtoDecode reads a JSON answer into out, or the refusal it carries.
func premiumtoDecode(path string, resp *http.Response, out any) error {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("premiumto %s: %w", path, err)
	}
	var env struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return fmt.Errorf("premiumto %s: unreadable answer (%s)", path, resp.Status)
	}
	if code := looseInt(env.Code); code != 200 {
		return &premiumtoRefusal{path: path, code: code, msg: strings.TrimSpace(env.Message)}
	}
	if out != nil && json.Unmarshal(raw, out) != nil {
		return fmt.Errorf("premiumto %s: unreadable answer", path)
	}
	return nil
}

func (p *PremiumTo) call(ctx context.Context, path string, out any) error {
	resp, err := p.get(ctx, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return premiumtoDecode(path, resp, out)
}

// Authenticate checks the id and key against traffic.php.
func (p *PremiumTo) Authenticate(ctx context.Context) error {
	return p.call(ctx, "/traffic.php", nil)
}

// Hosts reads hosts.php, the hosters switched on for download managers on the
// account's DLM page. The hosters premium.to serves only through its Storage
// queue are a separate list and not claimed.
func (p *PremiumTo) Hosts(ctx context.Context) (map[string]bool, error) {
	var got struct {
		Hosts []string `json:"hosts"`
	}
	if err := p.call(ctx, "/hosts.php", &got); err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, h := range got.Hosts {
		// The list carries "usenet" as well, which is no domain.
		if d := NormalizeHost(h); d != "" && strings.Contains(d, ".") {
			set[d] = true
		}
	}
	if len(set) == 0 {
		return nil, errors.New("premiumto /hosts.php: named no hosts; switch some on under DLM on premium.to")
	}
	return set, nil
}

// Unlock asks getfile.php for the link and hands on the server it redirects
// to. A file served by the API host itself would need the key on every
// request, which would then sit in the download's saved state, so that answer
// is refused.
func (p *PremiumTo) Unlock(ctx context.Context, link string) (Direct, error) {
	const path = "/getfile.php"
	resp, err := p.get(ctx, path, url.Values{"link": {link}})
	if err != nil {
		return Direct{}, err
	}
	defer resp.Body.Close()
	if mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); mt == "application/json" {
		err := premiumtoDecode(path, resp, nil)
		if err == nil {
			err = fmt.Errorf("premiumto %s: answered without a file", path)
		}
		return Direct{}, err
	}
	switch {
	case resp.StatusCode < 300:
		return Direct{}, fmt.Errorf("premiumto %s: premium.to serves this file only to requests carrying the API key, which the download engine does not send", path)
	case resp.StatusCode >= 400:
		return Direct{}, fmt.Errorf("premiumto %s: %s", path, resp.Status)
	}
	at, err := resp.Request.URL.Parse(resp.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(at.Scheme, "http") {
		return Direct{}, fmt.Errorf("premiumto %s: unreadable redirect", path)
	}
	return Direct{URL: at.String()}, nil
}

// Account reads traffic.php. premium.to sells traffic rather than time, so an
// account with traffic left counts as premium and one without as free.
func (p *PremiumTo) Account(ctx context.Context) (AccountInfo, error) {
	var got struct {
		Traffic        json.RawMessage `json:"traffic"`
		SpecialTraffic json.RawMessage `json:"specialtraffic"`
	}
	if err := p.call(ctx, "/traffic.php", &got); err != nil {
		return AccountInfo{}, err
	}
	if looseInt(got.Traffic)+looseInt(got.SpecialTraffic) > 0 {
		return AccountInfo{Tier: "premium"}, nil
	}
	return AccountInfo{Tier: "free"}, nil
}
