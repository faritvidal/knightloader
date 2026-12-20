package vikingfile

import (
	"context"
	"encoding/json"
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

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// DefaultSite is where VikingFile's API and file links answer.
const DefaultSite = "https://vikingfile.com"

// maxAnswer caps how much of a page or an answer is read. A file page is
// some 650 KB, most of it an inlined ad script.
const maxAnswer = 4 << 20

// maxBatch is as many hashes as check-file takes at once, by the API's
// documentation.
const maxBatch = 100

// maxCaptchaTries is how often one unlock asks for the Turnstile check again
// after the site turned an answer down.
const maxCaptchaTries = 3

// refusedWait is the pause after a refusal of the page other than a wrong
// answer to the captcha.
const refusedWait = 10 * time.Minute

// Client asks VikingFile's API about files and its file pages for the
// download link.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient talks to site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

// fileState is the API's word on one hash.
type fileState struct {
	Exist bool   `json:"exist"`
	Hash  string `json:"hash"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
}

// check asks check-file about up to maxBatch hashes and returns its answers
// by hash.
func (c *Client) check(ctx context.Context, ids []string) (map[string]fileState, error) {
	form := url.Values{}
	for _, id := range ids {
		form.Add("hash[]", id)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.site+"/api/check-file", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var list []fileState
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&list); err != nil {
		return nil, fmt.Errorf("vikingfile: check-file answered %d in a shape it does not use", resp.StatusCode)
	}
	out := map[string]fileState{}
	for _, f := range list {
		out[f.Hash] = f
	}
	return out, nil
}

var (
	namePattern    = regexp.MustCompile(`<h2 id="filename">([^<]*)</h2>`)
	sizePattern    = regexp.MustCompile(`<p id="size">([^<]*)</p>`)
	siteKeyPattern = regexp.MustCompile(`turnstile\.render\([^)]*?sitekey:\s*'([^']+)'`)
)

// page is what a file page offers for the download.
type page struct {
	name    string
	size    int64
	siteKey string
}

func readPage(body string) page {
	var p page
	if m := namePattern.FindStringSubmatch(body); m != nil {
		p.name = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	if m := sizePattern.FindStringSubmatch(body); m != nil {
		p.size = parseSize(m[1])
	}
	if m := siteKeyPattern.FindStringSubmatch(body); m != nil {
		p.siteKey = m[1]
	}
	return p
}

var _ hoster.AskingUnlocker = (*Client)(nil)

// Unlock is UnlockAsking with nobody to answer the Turnstile check.
func (c *Client) Unlock(ctx context.Context, raw, password string) (hoster.Link, error) {
	return c.UnlockAsking(ctx, raw, password, func(context.Context, hoster.Captcha) (string, error) {
		return "", hoster.ErrNoAnswer
	})
}

// UnlockAsking reads the file's page, has ask answer its Turnstile check and
// posts the answer back to the page, whose JSON holds the link. A refused
// answer is asked for again on a fresh page.
func (c *Client) UnlockAsking(ctx context.Context, raw, _ string, ask func(context.Context, hoster.Captcha) (string, error)) (hoster.Link, error) {
	id := fileID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("vikingfile: %s is not a link to a file", raw)
	}
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar
	for try := 1; try <= maxCaptchaTries; try++ {
		l, refused, err := c.unlockOnce(ctx, &hc, id, ask)
		if !refused {
			return l, err
		}
	}
	return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonCaptcha, Msg: "vikingfile: the answer to the captcha was not accepted"}
}

// unlockOnce goes through the page once. refused is an answer to the captcha
// the site did not take.
func (c *Client) unlockOnce(ctx context.Context, hc *http.Client, id string, ask func(context.Context, hoster.Captcha) (string, error)) (l hoster.Link, refused bool, err error) {
	body, at, status, err := get(ctx, hc, c.site+"/f/"+id)
	switch {
	case err != nil:
		return l, false, err
	case status == http.StatusNotFound:
		return l, false, hoster.Gone("vikingfile")
	case status != http.StatusOK:
		return l, false, fmt.Errorf("vikingfile: the file page answered %d", status)
	}
	p := readPage(body)
	if p.name == "File not found" {
		return l, false, hoster.Gone("vikingfile")
	}
	form := url.Values{}
	if p.siteKey != "" {
		answer, err := ask(ctx, hoster.Captcha{Kind: hoster.Turnstile, SiteKey: p.siteKey, PageURL: at})
		if err != nil {
			return l, false, fmt.Errorf("vikingfile: %w", err)
		}
		form.Set("cf-turnstile-response", answer)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, at, strings.NewReader(form.Encode()))
	if err != nil {
		return l, false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", at)
	resp, err := hc.Do(req)
	if err != nil {
		return l, false, err
	}
	defer resp.Body.Close()
	var a struct {
		Link  string `json:"link"`
		Error string `json:"error"`
	}
	// A refusal comes as a client error with the same JSON.
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&a); err != nil {
		return l, false, fmt.Errorf("vikingfile: the file page answered %d in a shape it does not use", resp.StatusCode)
	}
	switch {
	case strings.HasPrefix(a.Link, "http"):
		l = hoster.Link{URL: a.Link, Conns: maxConns, Name: p.name, Size: p.size, Headers: map[string]string{"Referer": at}}
		if u, err := url.Parse(a.Link); err == nil {
			var cookies []string
			for _, ck := range hc.Jar.Cookies(u) {
				cookies = append(cookies, ck.Name+"="+ck.Value)
			}
			if len(cookies) > 0 {
				l.Headers["Cookie"] = strings.Join(cookies, "; ")
			}
		}
		return l, false, nil
	case strings.Contains(strings.ToLower(a.Error), "captcha"):
		return l, true, nil
	case a.Error != "":
		return l, false, &hoster.WaitError{Wait: refusedWait, Why: "VikingFile turned the download down (" + a.Error + ")", Reason: core.ReasonUnavailable}
	}
	return l, false, fmt.Errorf("vikingfile: the file page answered %d without a link", resp.StatusCode)
}

// get reads target and returns the page with the address the redirects ended
// at.
func get(ctx context.Context, hc *http.Client, target string) (string, string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", "", 0, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	return string(b), resp.Request.URL.String(), resp.StatusCode, err
}

// parseSize reads a size as the site writes it, such as "152.56 MB", in
// binary units. 0 is a size it could not read.
func parseSize(s string) int64 {
	s = strings.TrimSpace(s)
	i := strings.IndexFunc(s, unicode.IsLetter)
	if i < 0 {
		i = len(s)
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s[:i]), ",", ""), 64)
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
