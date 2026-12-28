package signinbrowser

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// exchangeHeader marks the requests Exchange sends, so the guard holds their
// redirects instead of letting the page follow them.
const exchangeHeader = "X-Kl-Exchange"

// maxExchange caps the body of an answer the page reads, so a link that
// answers with a file instead of a page is not read into memory whole.
const maxExchange = 8 << 20

// pageSets are the request headers the page writes itself, or that fetch
// refuses to take.
var pageSets = map[string]bool{
	"cookie": true, "user-agent": true, "referer": true, "host": true, "content-length": true,
	"connection": true, "accept-encoding": true, "origin": true, "te": true, "trailer": true,
	"transfer-encoding": true, "upgrade": true, "keep-alive": true,
}

// exchangeScript sends a request with fetch from the page and reads the
// answer back as base64. A redirect the guard held makes fetch fail.
const exchangeScript = `(async (a) => {
	if (location.origin !== new URL(a.url).origin) return {error: 'the page is on ' + location.origin};
	const init = {method: a.method, headers: a.headers, credentials: 'include', redirect: 'follow', cache: 'no-store'};
	if (a.referrer) init.referrer = a.referrer;
	if (a.body !== null) init.body = Uint8Array.from(atob(a.body), c => c.charCodeAt(0));
	let r;
	try {
		r = await fetch(a.url, init);
	} catch (e) {
		return {error: String(e)};
	}
	const parts = [];
	let size = 0, cut = false;
	const reader = r.body ? r.body.getReader() : null;
	while (reader) {
		const {done, value} = await reader.read();
		if (done) break;
		parts.push(value);
		size += value.length;
		if (size > a.max) {
			cut = true;
			await reader.cancel();
			break;
		}
	}
	let bin = '';
	for (const p of parts) {
		for (let i = 0; i < p.length; i += 0x8000) bin += String.fromCharCode.apply(null, p.subarray(i, i + 0x8000));
	}
	return {status: r.status, url: r.url, headers: [...r.headers], body: btoa(bin), cut};
})`

type exchanged struct {
	Error   string      `json:"error"`
	Status  int         `json:"status"`
	Headers [][2]string `json:"headers"`
	Body    string      `json:"body"`
}

// Exchange sends req from the page in front of the window open for siteID,
// over the browser's connection with its cookies and user agent, once the
// cookies req carries are set in the browser. The page must be on req's
// origin. A redirect is not followed: it comes back as a 302 with its
// Location. The browser's cookies for req's host come back as Set-Cookie
// headers, so a client's jar keeps up with the browser's.
func (m *Manager) Exchange(ctx context.Context, siteID string, req *http.Request) (*http.Response, error) {
	s := m.current()
	if s == nil || s.site.ID != siteID {
		return nil, ErrNotOpen
	}
	return s.exchange(ctx, req)
}

func (s *session) exchange(ctx context.Context, req *http.Request) (*http.Response, error) {
	var body any
	if req.Body != nil {
		b, err := io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil {
			return nil, err
		}
		body = base64.StdEncoding.EncodeToString(b)
	}
	if err := s.setCookies(ctx, req); err != nil {
		return nil, err
	}
	token := newToken()
	headers := map[string]string{exchangeHeader: token}
	for name, values := range req.Header {
		if !pageSets[strings.ToLower(name)] && !strings.EqualFold(name, exchangeHeader) {
			headers[name] = strings.Join(values, ", ")
		}
	}
	args, err := json.Marshal(map[string]any{
		"url": req.URL.String(), "method": req.Method, "headers": headers, "body": body,
		"referrer": req.Header.Get("Referer"), "max": maxExchange,
	})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.moved[token] = ""
	s.mu.Unlock()
	defer s.forgetExchange(token)
	page := s.front().session
	world, err := s.ownWorld(ctx, page)
	if err != nil {
		return nil, err
	}
	raw, err := s.evaluate(ctx, page, world, exchangeScript+"("+string(args)+")")
	if err != nil {
		return nil, err
	}
	var got exchanged
	if err := json.Unmarshal(raw, &got); err != nil {
		return nil, fmt.Errorf("signinbrowser: the page's answer cannot be read: %w", err)
	}
	resp := &http.Response{
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header:  http.Header{},
		Request: req,
	}
	if got.Error != "" {
		to := s.movedTo(token)
		if to == "" {
			return nil, errors.New("signinbrowser: the page's request failed: " + got.Error)
		}
		resp.StatusCode = http.StatusFound
		resp.Header.Set("Location", to)
		got.Body = ""
	} else {
		resp.StatusCode = got.Status
		for _, h := range got.Headers {
			resp.Header.Add(h[0], h[1])
		}
	}
	// fetch hands over the body unpacked.
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("Content-Length")
	b, err := base64.StdEncoding.DecodeString(got.Body)
	if err != nil {
		return nil, err
	}
	resp.Status = fmt.Sprintf("%d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	resp.Body = io.NopCloser(bytes.NewReader(b))
	resp.ContentLength = int64(len(b))
	cookies, err := s.cookies(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range cookies {
		if c.ownedBy(req.URL.Hostname()) {
			resp.Header.Add("Set-Cookie", c.setCookie())
		}
	}
	return resp, nil
}

// ownWorld makes a script world in page that shares its origin and nothing its
// scripts put in the way of fetch or btoa. It ends when page moves on.
func (s *session) ownWorld(ctx context.Context, page string) (int64, error) {
	var tree struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if err := s.c.call(ctx, page, "Page.getFrameTree", nil, &tree); err != nil {
		return 0, err
	}
	var made struct {
		ID int64 `json:"executionContextId"`
	}
	err := s.c.call(ctx, page, "Page.createIsolatedWorld", map[string]string{"frameId": tree.FrameTree.Frame.ID}, &made)
	return made.ID, err
}

func newToken() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// browserCookie is a cookie as the DevTools protocol reports it.
type browserCookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"`
	Secure   bool    `json:"secure"`
	HTTPOnly bool    `json:"httpOnly"`
	Session  bool    `json:"session"`
}

func (c browserCookie) ownedBy(host string) bool {
	d := strings.ToLower(strings.TrimPrefix(c.Domain, "."))
	host = strings.ToLower(host)
	return host == d || strings.HasPrefix(c.Domain, ".") && strings.HasSuffix(host, "."+d)
}

func (c browserCookie) setCookie() string {
	hc := &http.Cookie{Name: c.Name, Value: c.Value, Path: c.Path, Secure: c.Secure, HttpOnly: c.HTTPOnly}
	if strings.HasPrefix(c.Domain, ".") {
		hc.Domain = strings.TrimPrefix(c.Domain, ".")
	}
	if !c.Session && c.Expires > 0 {
		hc.Expires = time.Unix(int64(c.Expires), 0)
	}
	return hc.String()
}

func (s *session) cookies(ctx context.Context) ([]browserCookie, error) {
	var res struct {
		Cookies []browserCookie `json:"cookies"`
	}
	err := s.c.call(ctx, "", "Storage.getCookies", nil, &res)
	return res.Cookies, err
}

// setCookies sets the cookies req carries that the browser does not hold for
// its host already.
func (s *session) setCookies(ctx context.Context, req *http.Request) error {
	line := req.Header.Get("Cookie")
	if line == "" {
		return nil
	}
	sent, err := http.ParseCookie(line)
	if err != nil {
		return nil
	}
	held, err := s.cookies(ctx)
	if err != nil {
		return err
	}
	at := req.URL.Scheme + "://" + req.URL.Host + "/"
	var missing []map[string]any
	for _, c := range sent {
		holds := false
		for _, h := range held {
			if h.Name == c.Name && h.Value == c.Value && h.ownedBy(req.URL.Hostname()) {
				holds = true
				break
			}
		}
		if !holds {
			missing = append(missing, map[string]any{"name": c.Name, "value": c.Value, "url": at})
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return s.c.call(ctx, "", "Storage.setCookies", map[string]any{"cookies": missing}, nil)
}

// pausedExchange is what decide reads of a paused request for the exchanges.
// A request paused on its answer carries the answer's status.
type pausedExchange struct {
	RequestID string `json:"requestId"`
	Request   struct {
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	} `json:"request"`
	Status  int `json:"responseStatusCode"`
	Headers []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"responseHeaders"`
}

// holdExchange handles a request that belongs to an exchange. Its answer is
// paused too: a redirect is held there and its target noted, since a page
// may not follow one to another site, and fetch would not say where it
// pointed. It reports whether it handled the pause, and for an exchange's own
// request, which the guard has yet to allow, the headers to send it with,
// without the mark.
func (s *session) holdExchange(ctx context.Context, raw json.RawMessage) (handled bool, headers []map[string]string) {
	var ev pausedExchange
	if json.Unmarshal(raw, &ev) != nil {
		return false, nil
	}
	if ev.Status != 0 {
		s.mu.Lock()
		token := s.exchangeOf[ev.RequestID]
		s.mu.Unlock()
		if token == "" {
			return false, nil
		}
		location := ""
		for _, h := range ev.Headers {
			if strings.EqualFold(h.Name, "Location") {
				location = h.Value
			}
		}
		at, err := url.Parse(ev.Request.URL)
		to, err2 := url.Parse(location)
		if ev.Status/100 != 3 || location == "" || err != nil || err2 != nil {
			_ = s.c.call(ctx, "", "Fetch.continueResponse", map[string]string{"requestId": ev.RequestID}, nil)
			return true, nil
		}
		s.mu.Lock()
		s.moved[token] = at.ResolveReference(to).String()
		s.mu.Unlock()
		_ = s.c.call(ctx, "", "Fetch.failRequest", map[string]string{"requestId": ev.RequestID, "errorReason": "Aborted"}, nil)
		return true, nil
	}
	token := ""
	for name, v := range ev.Request.Headers {
		if strings.EqualFold(name, exchangeHeader) {
			token = v
		} else {
			headers = append(headers, map[string]string{"name": name, "value": v})
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// The page's own requests may carry the header too.
	if _, ours := s.moved[token]; !ours {
		return false, nil
	}
	s.exchangeOf[ev.RequestID] = token
	return false, headers
}

func (s *session) movedTo(token string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.moved[token]
}

func (s *session) forgetExchange(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.moved, token)
	for id, t := range s.exchangeOf {
		if t == token {
			delete(s.exchangeOf, id)
		}
	}
}
