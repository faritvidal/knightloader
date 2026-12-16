package xfsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// maxAnswer caps how much of an answer is read. One is a few kilobytes, most
// of it the advertising and the premium plans.
const maxAnswer = 2 << 20

// maxCaptchaTries is how many answers a download gives the site before it
// fails.
const maxCaptchaTries = 3

// limitWait is the pause after the address used up its free downloads when
// the site does not say for how long.
const limitWait = time.Hour

// freeLabel is what the free button sends, as the site's English page labels
// it.
const freeLabel = "Free Download"

// number is a figure the site writes as a number or as a string, with commas
// between the thousands.
type number int64

func (n *number) UnmarshalJSON(b []byte) error {
	s := strings.ReplaceAll(strings.Trim(string(b), `"`), ",", "")
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	*n = number(v)
	return err
}

// answer is what the site answers an op with. The fields are the ones the
// front end's download page reads.
type answer struct {
	// View is the step the file page shows: no_file, deleted, buy_file,
	// premium_only, download0 (free or premium), download1 (the countdown
	// and the captcha) or download2 (the link).
	View      string `json:"view"`
	Msg       string `json:"msg"`
	Error     string `json:"error"`
	Redirect  string `json:"redirect"`
	Countdown number `json:"countdown"`
	Rand      string `json:"rand"`
	Referer   string `json:"referer"`
	Free      string `json:"method_free"`
	Captcha   *struct {
		HTML string `json:"html"`
		Rand string `json:"rand"`
	} `json:"captcha"`
	File struct {
		Name     string `json:"file_name"`
		Bytes    number `json:"dl_bytes"`
		Password number `json:"pass_required"`
		Link     string `json:"direct_link"`
		Link2    string `json:"direct_link2"`
	} `json:"file"`
}

// Client asks one site about its files and for their download links.
type Client struct {
	site *Site
	base string
	hc   *http.Client

	// Sleep sits out the countdown before a free download.
	Sleep func(ctx context.Context, d time.Duration) error
}

// NewClient asks site at base, site.Origin() outside tests, through hc.
func NewClient(site *Site, base string, hc *http.Client) *Client {
	return &Client{site: site, base: strings.TrimSuffix(base, "/"), hc: hc, Sleep: hoster.Sleep}
}

// Site is the hoster the client asks.
func (c *Client) Site() *Site { return c.site }

// call sends args as the op they name and decodes the answer. A refusal the
// site words itself comes back as an error.
func (c *Client) call(ctx context.Context, hc *http.Client, args map[string]any) (answer, error) {
	body, err := json.Marshal(args)
	if err != nil {
		return answer{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/", bytes.NewReader(body))
	if err != nil {
		return answer{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return answer{}, fmt.Errorf("%s: %w", c.site.Name, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return answer{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return answer{}, fmt.Errorf("%s: the site answered %d", c.site.Name, resp.StatusCode)
	}
	var a answer
	if err := json.Unmarshal(b, &a); err != nil {
		return answer{}, fmt.Errorf("%s: the site answered with something other than its JSON", c.site.Name)
	}
	if a.Error != "" {
		return answer{}, fmt.Errorf("%s: %s", c.site.Name, plain(a.Error))
	}
	return a, nil
}

// file asks for the file page of code, with the free download's first step
// taken when free is set.
func (c *Client) file(ctx context.Context, hc *http.Client, code string, free bool) (answer, error) {
	args := map[string]any{"op": "download1", "id": code, "fname": "", "referer": ""}
	if free {
		args["method_free"] = freeLabel
	}
	a, err := c.call(ctx, hc, args)
	if err != nil {
		return a, err
	}
	return a, c.hold(a)
}

var (
	waitPattern   = regexp.MustCompile(`(?i)You have to wait ((?:\d+\s+[a-z]+,?\s*)+)`)
	spanPattern   = regexp.MustCompile(`(?i)(\d+)\s+(hour|minute|second)`)
	limitPattern  = regexp.MustCompile(`(?i)reached the download[- ]limit|download limit (?:is )?reached`)
	tooBigPattern = regexp.MustCompile(`(?i)You can download files up to \d+`)
	wrongCaptcha  = regexp.MustCompile(`(?i)Wrong captcha`)
	wrongPassword = regexp.MustCompile(`(?i)Wrong password`)
	signInPath    = regexp.MustCompile(`^/(?:login|register)(?:/|$)`)
	markupPattern = regexp.MustCompile(`<[^>]*>`)
)

const (
	errPremiumOnly     = "the owner keeps this file for premium accounts"
	errPasswordMissing = "the file is protected by a password, and the download has no download password"
)

// hold is why an answer holds the download back, nil when nothing stands in
// the way.
func (c *Client) hold(a answer) error {
	name := c.site.Name
	if a.Redirect != "" {
		if u, err := url.Parse(a.Redirect); err == nil && signInPath.MatchString(u.Path) {
			return &hoster.Refusal{Reason: core.ReasonAuth, Msg: name + ": the site lets only signed-in accounts download"}
		}
	}
	switch a.View {
	case "no_file", "deleted":
		return hoster.Gone(name)
	case "premium_only", "buy_file":
		return &hoster.Refusal{Reason: core.ReasonAuth, Msg: name + ": " + errPremiumOnly}
	}
	if m := waitPattern.FindStringSubmatch(a.Msg); m != nil {
		var wait time.Duration
		for _, s := range spanPattern.FindAllStringSubmatch(m[1], -1) {
			n, _ := strconv.Atoi(s[1])
			unit := map[string]time.Duration{"hour": time.Hour, "minute": time.Minute, "second": time.Second}[strings.ToLower(s[2])]
			wait += time.Duration(n) * unit
		}
		// A second more, so the next try does not come a moment early.
		return &hoster.WaitError{Wait: wait + time.Second, Why: name + " spaces out free downloads", Reason: core.ReasonLimit}
	}
	switch {
	case limitPattern.MatchString(a.Msg):
		return &hoster.WaitError{Wait: limitWait, Why: name + "'s limit for free downloads is reached", Reason: core.ReasonLimit}
	case tooBigPattern.MatchString(a.Msg):
		return &hoster.Refusal{Reason: core.ReasonAuth, Msg: name + ": " + errPremiumOnly}
	}
	return nil
}

var _ hoster.AskingUnlocker = (*Client)(nil)

// Unlock is UnlockAsking with nobody to answer a captcha.
func (c *Client) Unlock(ctx context.Context, raw, password string) (hoster.Link, error) {
	return c.UnlockAsking(ctx, raw, password, func(context.Context, hoster.Captcha) (string, error) {
		return "", hoster.ErrNoAnswer
	})
}

// UnlockAsking takes the free download's steps: the free button, the
// captcha, which ask answers, and the countdown, and returns the link.
func (c *Client) UnlockAsking(ctx context.Context, raw, password string, ask func(context.Context, hoster.Captcha) (string, error)) (hoster.Link, error) {
	code := c.site.code(raw)
	if code == "" {
		return hoster.Link{}, fmt.Errorf("%s: %s is not a link to a file", c.site.Name, raw)
	}
	hc := hoster.Session(c.hc)
	a, err := c.file(ctx, hc, code, false)
	if err != nil {
		return hoster.Link{}, err
	}
	if a.View == "download0" {
		if a, err = c.file(ctx, hc, code, true); err != nil {
			return hoster.Link{}, err
		}
	}
	pageURL := c.site.Origin() + "/" + code
	for tries := 0; ; {
		switch a.View {
		case "download2":
			return c.link(a)
		case "download1":
		default:
			return hoster.Link{}, fmt.Errorf("%s: the site answered with a step KnightLoader does not know (%q)", c.site.Name, a.View)
		}
		if tries == maxCaptchaTries {
			return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonCaptcha, Msg: c.site.Name + ": the answer to the captcha was not accepted"}
		}
		tries++
		args := map[string]any{"op": "download2", "id": code, "rand": a.Rand, "referer": a.Referer,
			"method_free": a.Free, "method_premium": "", "adblock_detected": 0}
		if a.File.Password != 0 {
			if password == "" {
				return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: c.site.Name + ": " + errPasswordMissing}
			}
			args["password"] = password
		}
		started := time.Now()
		if a.Captcha != nil && a.Captcha.HTML != "" {
			fields, err := c.solveCaptcha(ctx, hc, a.Captcha.HTML, pageURL, ask)
			if err != nil {
				return hoster.Link{}, err
			}
			for k, v := range fields {
				args[k] = v
			}
			if a.Captcha.Rand != "" {
				args["rand"] = a.Captcha.Rand
			}
		}
		// The countdown runs while the captcha is answered, as on the page,
		// and a second more for the site's own clock.
		if left := time.Duration(a.Countdown)*time.Second - time.Since(started); left > -time.Second {
			if err := c.Sleep(ctx, left+time.Second); err != nil {
				return hoster.Link{}, err
			}
		}
		next, err := c.call(ctx, hc, args)
		switch {
		case err != nil:
			return hoster.Link{}, err
		case wrongPassword.MatchString(next.Msg):
			return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: c.site.Name + ": the download password was not accepted"}
		case !wrongCaptcha.MatchString(next.Msg):
			if err := c.hold(next); err != nil {
				return hoster.Link{}, err
			}
		}
		a = next
	}
}

// link is the download link a download2 answer hands out.
func (c *Client) link(a answer) (hoster.Link, error) {
	link := a.File.Link2
	if link == "" {
		link = a.File.Link
	}
	if link == "" {
		return hoster.Link{}, errors.New(c.site.Name + ": the site answered without a download link")
	}
	return hoster.Link{URL: link, Conns: 1, Name: a.File.Name, Size: int64(a.File.Bytes)}, nil
}

// plain is a message of the site without its markup.
func plain(s string) string {
	s = markupPattern.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}
