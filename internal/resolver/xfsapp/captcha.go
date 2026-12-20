package xfsapp

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// maxImage caps the picture of a picture captcha.
const maxImage = 1 << 20

var (
	tagPattern     = regexp.MustCompile(`<div\b[^>]*>`)
	classPattern   = regexp.MustCompile(`class=["']([^"']*)["']`)
	siteKeyPattern = regexp.MustCompile(`data-sitekey=["']([^"']+)["']`)
	digitPattern   = regexp.MustCompile(`padding-left:\s*(\d+)px[^>]*>\s*&#(\d+);`)
	picturePattern = regexp.MustCompile(`<img\b[^>]*\bsrc=["']([^"']+)["']`)
)

// widgets are the classes of the captcha widgets the site may show.
var widgets = map[string]hoster.CaptchaKind{"g-recaptcha": hoster.Recaptcha, "h-captcha": hoster.HCaptcha, "cf-turnstile": hoster.Turnstile}

// solveCaptcha answers the captcha the site wrote as markup for the file page
// at pageURL and returns the fields the answer goes in. The script's plain
// captcha spells its digits out, each placed by its padding, and is read
// here. Any other goes to ask.
func (c *Client) solveCaptcha(ctx context.Context, hc *http.Client, markup, pageURL string, ask func(context.Context, hoster.Captcha) (string, error)) (map[string]string, error) {
	if digits := spelled(markup); digits != "" {
		return map[string]string{"code": digits}, nil
	}
	ch, err := c.captcha(ctx, hc, markup, pageURL)
	if err != nil {
		return nil, err
	}
	token, err := ask(ctx, ch)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.site.Name, err)
	}
	switch ch.Kind {
	case hoster.Recaptcha:
		return map[string]string{"g-recaptcha-response": token}, nil
	case hoster.HCaptcha:
		return map[string]string{"h-captcha-response": token, "g-recaptcha-response": token}, nil
	case hoster.Turnstile:
		return map[string]string{"cf-turnstile-response": token, "g-recaptcha-response": token}, nil
	}
	return map[string]string{"code": token}, nil
}

// captcha is the widget or the picture markup shows.
func (c *Client) captcha(ctx context.Context, hc *http.Client, markup, pageURL string) (hoster.Captcha, error) {
	for _, tag := range tagPattern.FindAllString(markup, -1) {
		class, key := classPattern.FindStringSubmatch(tag), siteKeyPattern.FindStringSubmatch(tag)
		if class == nil || key == nil {
			continue
		}
		for name := range strings.FieldsSeq(class[1]) {
			if kind, ok := widgets[name]; ok {
				return hoster.Captcha{Kind: kind, SiteKey: key[1], PageURL: pageURL}, nil
			}
		}
	}
	m := picturePattern.FindStringSubmatch(markup)
	if m == nil {
		return hoster.Captcha{}, fmt.Errorf("%s: the site asks for a captcha of a kind KnightLoader does not know", c.site.Name)
	}
	img, err := c.picture(ctx, hc, html.UnescapeString(m[1]), pageURL)
	if err != nil {
		return hoster.Captcha{}, err
	}
	return hoster.Captcha{Kind: hoster.Image, PageURL: pageURL, Image: img}, nil
}

func (c *Client) picture(ctx context.Context, hc *http.Client, src, pageURL string) ([]byte, error) {
	u, err := url.Parse(c.base + "/")
	if err == nil {
		u, err = u.Parse(src)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: the captcha's picture is nowhere: %w", c.site.Name, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Referer", pageURL)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: the captcha's picture answered %d", c.site.Name, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxImage))
}

// spelled reads the digits of the plain captcha from left to right, "" for
// markup that is no such captcha.
func spelled(markup string) string {
	type digit struct {
		left int
		r    rune
	}
	var ds []digit
	for _, m := range digitPattern.FindAllStringSubmatch(markup, -1) {
		left, _ := strconv.Atoi(m[1])
		r, _ := strconv.Atoi(m[2])
		ds = append(ds, digit{left, rune(r)})
	}
	slices.SortFunc(ds, func(a, b digit) int { return a.left - b.left })
	var b strings.Builder
	for _, d := range ds {
		b.WriteRune(d.r)
	}
	return b.String()
}
