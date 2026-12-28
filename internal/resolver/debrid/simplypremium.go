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
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// SimplyPremium speaks Simply-Premium's apiV2.php, the HighWay platform that
// high-way.me runs as well. It has no public documentation; the calls, fields
// and numbered error codes follow JDownloader's HighWayCore.java and
// SimplyPremiumCom2.java and the answers the live API gives. The API key buys
// a session cookie, which every later call carries.
type SimplyPremium struct {
	key  string
	site string
	hc   *http.Client
	// poll is the longest wait between two looks at a file Simply-Premium is
	// still fetching to its own servers.
	poll time.Duration

	mu       loginLock
	loggedIn bool

	capMu     sync.Mutex
	chunkCaps map[string]int
}

func NewSimplyPremium(key string) *SimplyPremium {
	jar, _ := cookiejar.New(nil)
	hc := httpx.New(httpx.Options{Class: httpx.ClassDebrid, Internet: true, Timeout: 60 * time.Second})
	hc.Jar = jar
	return &SimplyPremium{
		key:       key,
		site:      "https://www.simply-premium.com",
		hc:        hc,
		poll:      30 * time.Second,
		mu:        newLoginLock(),
		chunkCaps: map[string]int{},
	}
}

func (*SimplyPremium) ID() string    { return "simplypremium" }
func (*SimplyPremium) Label() string { return "Simply-Premium" }

// simplypremiumRefusal is an answer with a code other than 0.
type simplypremiumRefusal struct {
	path string
	code int64
	msg  string
}

func (e *simplypremiumRefusal) Error() string {
	var why string
	switch e.code {
	case 1:
		why = "the API key was refused"
	case 2:
		why = "the session was not accepted"
	case 3, 5, 12:
		why = "the account cannot download right now"
	case 9:
		why = "the file was not found, so the link is probably dead"
	case 10:
		why = "Simply-Premium cannot serve this hoster right now"
	case 13:
		why = "the file is password protected"
	default:
		why = fmt.Sprintf("refused with code %d", e.code)
	}
	if e.msg != "" {
		why += " (" + e.msg + ")"
	}
	return "simplypremium " + e.path + ": " + why
}

func simplypremiumSessionLost(err error) bool {
	var r *simplypremiumRefusal
	return errors.As(err, &r) && r.code == 2
}

// send GETs target, or POSTs form to it, and returns the body of an answer
// whose code is 0 or absent.
func (s *SimplyPremium) send(ctx context.Context, what, target string, form url.Values) ([]byte, error) {
	method, body := http.MethodGet, io.Reader(nil)
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("simplypremium %s: %w", what, httpx.StripURL(err))
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("simplypremium %s: %w", what, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("simplypremium %s: %w", what, err)
	}
	var env struct {
		Code  json.RawMessage `json:"code"`
		Error string          `json:"error"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return nil, fmt.Errorf("simplypremium %s: unreadable answer (%s)", what, resp.Status)
	}
	if code := looseInt(env.Code); code != 0 {
		return nil, &simplypremiumRefusal{path: what, code: code, msg: strings.TrimSpace(env.Error)}
	}
	return raw, nil
}

// loginLocked trades the key for a session cookie. s.mu must be held.
func (s *SimplyPremium) loginLocked(ctx context.Context) error {
	s.loggedIn = false
	if s.key == "" {
		return errors.New("simplypremium: an API key is required")
	}
	if _, err := s.send(ctx, "login", s.site+"/apiV2.php?login", url.Values{"apikey": {s.key}}); err != nil {
		return err
	}
	s.loggedIn = true
	return nil
}

// Authenticate logs in afresh, so a session left from an older key cannot
// vouch for the stored one.
func (s *SimplyPremium) Authenticate(ctx context.Context) error {
	if err := s.mu.lock(ctx); err != nil {
		return err
	}
	defer s.mu.unlock()
	return s.loginLocked(ctx)
}

// authed sends a call on the session, logging in first when there is none
// and once more when the session has lapsed.
func (s *SimplyPremium) authed(ctx context.Context, what, target string) ([]byte, error) {
	if err := s.mu.lock(ctx); err != nil {
		return nil, err
	}
	if !s.loggedIn {
		if err := s.loginLocked(ctx); err != nil {
			s.mu.unlock()
			return nil, err
		}
	}
	s.mu.unlock()
	raw, err := s.send(ctx, what, target, nil)
	if !simplypremiumSessionLost(err) {
		return raw, err
	}
	if err := s.Authenticate(ctx); err != nil {
		return nil, err
	}
	return s.send(ctx, what, target, nil)
}

// simplypremiumOverview is the answer of apiV2.php?hoster&user.
type simplypremiumOverview struct {
	Premium bool `json:"premium"`
	User    struct {
		PremiumUntil      json.RawMessage `json:"premium_bis"`
		PremiumTraffic    json.RawMessage `json:"premium_traffic"`
		PremiumMax        json.RawMessage `json:"premium_max"`
		FreeTraffic       json.RawMessage `json:"free_traffic"`
		RemainFreeTraffic json.RawMessage `json:"remain_free_traffic"`
	} `json:"user"`
	Hoster []struct {
		Name             string          `json:"name"`
		Active           json.RawMessage `json:"active"`
		Chunks           json.RawMessage `json:"chunks"`
		Resume           json.RawMessage `json:"resume"`
		MaxTrafficDaily  json.RawMessage `json:"maxTrafficDaily"`
		LeftTrafficDaily json.RawMessage `json:"remainingTrafficDaily"`
	} `json:"hoster"`
}

func (s *SimplyPremium) overview(ctx context.Context) (simplypremiumOverview, error) {
	var got simplypremiumOverview
	raw, err := s.authed(ctx, "hoster list", s.site+"/apiV2.php?hoster&user")
	if err != nil {
		return got, err
	}
	if json.Unmarshal(raw, &got) != nil {
		return got, errors.New("simplypremium hoster list: unreadable answer")
	}
	return got, nil
}

// Hosts reads the hoster list. A host that is switched off or has used up its
// daily traffic is left out, as are entries such as "usenet" or "WebDav" that
// name a feature rather than a domain.
func (s *SimplyPremium) Hosts(ctx context.Context) (map[string]bool, error) {
	got, err := s.overview(ctx)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	caps := map[string]int{}
	for _, h := range got.Hoster {
		d := NormalizeHost(h.Name)
		if d == "" || !strings.Contains(d, ".") || looseInt(h.Active) != 1 {
			continue
		}
		// -1 means no daily cap.
		if looseInt(h.MaxTrafficDaily) != -1 && looseInt(h.LeftTrafficDaily) == 0 {
			continue
		}
		set[d] = true
		chunks := int(looseInt(h.Chunks))
		if looseInt(h.Resume) != 1 {
			chunks = 1
		}
		if chunks > 0 {
			caps[d] = chunks
		}
	}
	if len(set) == 0 {
		return nil, errors.New("simplypremium hoster list: named no active hosts")
	}
	s.capMu.Lock()
	s.chunkCaps = caps
	s.capMu.Unlock()
	return set, nil
}

// HostLimit satisfies HostLimiter with the host's chunk count, and 0 for a
// host the list has not been read for.
func (s *SimplyPremium) HostLimit(host string) int {
	s.capMu.Lock()
	defer s.capMu.Unlock()
	return s.chunkCaps[NormalizeHost(host)]
}

// simplypremiumLoad is the answer of load.php and of its cache poll.
type simplypremiumLoad struct {
	Download    string          `json:"download"`
	Cache       string          `json:"cache"`
	CacheStatus string          `json:"cacheStatus"`
	RetryIn     json.RawMessage `json:"retry_in_seconds"`
	Progress    json.RawMessage `json:"percentage_Complete"`
}

// Unlock asks load.php for the link. For some hosters Simply-Premium first
// fetches the file to its own servers and answers with a cache address to
// poll, which reads i or s in cacheStatus once the file is there.
func (s *SimplyPremium) Unlock(ctx context.Context, link string) (Direct, error) {
	raw, err := s.authed(ctx, "load", s.site+"/load.php?"+url.Values{"json": {"1"}, "link": {link}}.Encode())
	if err != nil {
		return Direct{}, err
	}
	var got simplypremiumLoad
	_ = json.Unmarshal(raw, &got)
	if got.Cache != "" {
		site, _ := url.Parse(s.site)
		at, err := site.Parse(got.Cache)
		if err != nil {
			return Direct{}, errors.New("simplypremium load: unreadable cache address")
		}
		poll := at.String()
		for got.CacheStatus != "i" && got.CacheStatus != "s" {
			wait := min(time.Duration(max(looseInt(got.RetryIn), 1))*time.Second, s.poll)
			msg := "simplypremium: the file is still on its way to Simply-Premium"
			if p := looseInt(got.Progress); p > 0 {
				msg += fmt.Sprintf(" (%d%%)", p)
			}
			select {
			case <-ctx.Done():
				return Direct{}, fmt.Errorf("%s: %w", msg, ctx.Err())
			case <-time.After(wait):
			}
			raw, err := s.send(ctx, "cache", poll, nil)
			if err != nil {
				return Direct{}, err
			}
			got = simplypremiumLoad{}
			_ = json.Unmarshal(raw, &got)
		}
	}
	if !strings.HasPrefix(got.Download, "http") {
		return Direct{}, errors.New("simplypremium load: no direct link returned")
	}
	return Direct{URL: got.Download}, nil
}

// Account reads the plan and traffic from the hoster list's user part. A
// premium account has a traffic allowance until premium_bis, a free one a
// daily allowance.
func (s *SimplyPremium) Account(ctx context.Context) (AccountInfo, error) {
	got, err := s.overview(ctx)
	if err != nil {
		return AccountInfo{}, err
	}
	u := got.User
	if !got.Premium {
		limit := looseInt(u.FreeTraffic)
		return AccountInfo{Tier: "free", Traffic: TrafficInfo{
			LimitBytes: limit,
			UsedBytes:  max(limit-looseInt(u.RemainFreeTraffic), 0),
		}}, nil
	}
	info := AccountInfo{Tier: "premium"}
	if until := looseInt(u.PremiumUntil); until > 0 {
		info.ExpiresAt = time.Unix(until, 0).UTC()
	}
	if limit := looseInt(u.PremiumMax); limit > 0 {
		info.Traffic.LimitBytes = limit
		info.Traffic.UsedBytes = max(limit-looseInt(u.PremiumTraffic), 0)
	}
	return info, nil
}
