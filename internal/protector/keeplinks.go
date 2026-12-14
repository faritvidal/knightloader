package protector

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// keeplinks reads a Keeplinks page. A first form only asks to proceed, the
// next one carries the captcha the uploader picked and the password when
// there is one, and the page behind it lists the links.
type keeplinks struct{}

var (
	keeplinksHosts = map[string]bool{"keeplinks.org": true, "keeplinks.me": true, "keeplinks.eu": true, "keeplinks.co": true}
	keeplinksPath  = regexp.MustCompile(`^/(?:p\d*|d)/[A-Za-z0-9]+$`)

	klOffline = regexp.MustCompile(`(?i)>\s*404 Page/File not found\s*<|This link does not exist|The page/file you've requested has been moved`)
	klLink    = regexp.MustCompile(`(?s)<lab?le[^>]+class="num(?:live|direct)[^"]*"[^>]*>.*?href="([^"]+)"`)
	klTitle   = regexp.MustCompile(`(?s)<h5>\s*Information\b.*?class="form_box_title"[^>]*>(.*?)</label>`)
	// The links page keeps an old Direct Link box inside a comment, with
	// placeholder links that lead nowhere.
	klComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	klBox     = regexp.MustCompile(`(?i)\b(?:live|direct)\s*(?:<[^>]*>\s*)*link\b`)

	// The picture captchas, with the field each answer goes in and the
	// captchatype the form names it by.
	klImages = []struct {
		src             *regexp.Regexp
		field, typeName string
	}{
		{regexp.MustCompile(`["']([^"']*/coolcaptcha/captcha\.php[^"']*)["']`), "captcha_cool", "Cool"},
		{regexp.MustCompile(`["']([^"']*/simplecaptcha/captcha\.php[^"']*)["']`), "norobot", "Simple"},
		{regexp.MustCompile(`["']([^"']*/basiccaptcha/securimage_show[^"']*)["']`), "ct_captcha", ""},
	}
)

func (keeplinks) match(u *url.URL) bool {
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	return keeplinksHosts[host] && keeplinksPath.MatchString(u.Path)
}

// maxKeeplinksForms bounds the forms sent for one page: the proceed step
// and a few rounds of captcha and password.
const maxKeeplinksForms = 6

func (keeplinks) open(ctx context.Context, s *session, u *url.URL, _ string) (Folder, error) {
	start := url.URL{Scheme: "https", Host: "www.keeplinks.org", Path: u.Path}
	p, err := s.get(ctx, start.String())
	if err != nil {
		return Folder{}, err
	}
	if p.status == http.StatusNotFound || strings.HasSuffix(p.url.Path, "/404") || klOffline.MatchString(p.body) {
		return Folder{}, ErrOffline
	}
	if p.status != http.StatusOK {
		return Folder{}, fmt.Errorf("%w: the page answered %d", ErrHandOver, p.status)
	}
	var f Folder
	asked, wrong := false, false
	for range maxKeeplinksForms {
		pf, ok := klProtectForm(p.body)
		if !ok {
			break
		}
		v := pf.values()
		needs := false
		if pf.has("password") {
			pw, err := s.pw.next(ctx, wrong)
			if err != nil {
				return f, err
			}
			v.Set("password", pw)
			f.Password, needs = pw, true
		}
		if err := klCaptcha(ctx, s, p, pf, v); err == nil {
			needs = true
		} else if err != errNoCaptcha {
			return f, err
		}
		if !needs {
			// The proceed step, sent as its button would send it.
			for _, in := range pf.inputs {
				if in.name != "" && (in.typ == "button" || in.typ == "submit") {
					v.Set(in.name, in.value)
				}
			}
		}
		wrong = asked
		asked = asked || needs
		if p, err = s.submit(ctx, p.url, pf, v); err != nil {
			return f, err
		}
	}
	if pf, ok := klProtectForm(p.body); ok {
		if pf.has("password") {
			return f, ErrPassword
		}
		return f, ErrCaptcha
	}
	if host := strings.TrimPrefix(strings.ToLower(p.url.Hostname()), "www."); !keeplinksHosts[host] {
		f.Links = []string{p.url.String()}
		return f, nil
	}
	body := klComment.ReplaceAllString(p.body, "")
	if m := klTitle.FindStringSubmatch(body); m != nil {
		f.Title = text(m[1])
	}
	for _, m := range klLink.FindAllStringSubmatch(body, -1) {
		link := strings.ReplaceAll(m[1], "&amp;", "&")
		if lu, err := url.Parse(link); err == nil && (lu.Scheme == "http" || lu.Scheme == "https") {
			f.Links = append(f.Links, link)
		}
	}
	if len(f.Links) == 0 && !klBox.MatchString(body) {
		return f, fmt.Errorf("%w: the page shows no links", ErrHandOver)
	}
	return f, nil
}

func klProtectForm(body string) (form, bool) {
	for _, f := range forms(body) {
		if f.id == "frmprotect" {
			return f, true
		}
	}
	return form{}, false
}

var errNoCaptcha = fmt.Errorf("%w: no captcha", ErrHandOver)

// klCaptcha answers the captcha of pf into v. errNoCaptcha is a form without
// one.
func klCaptcha(ctx context.Context, s *session, p *page, pf form, v url.Values) error {
	markup := pf.html
	if _, _, _, ok := widgetIn(markup); !ok {
		markup = p.body
	}
	if kind, key, field, ok := widgetIn(markup); ok {
		answer, err := s.captcha(ctx, hoster.Captcha{Kind: kind, SiteKey: key, PageURL: p.url.String()})
		if err != nil {
			return err
		}
		v.Set(field, answer)
		if kind == hoster.HCaptcha {
			v.Set("g-recaptcha-response", answer)
		}
		return nil
	}
	for _, c := range klImages {
		m := c.src.FindStringSubmatch(pf.html)
		if m == nil {
			continue
		}
		img, err := s.image(ctx, p.url, strings.ReplaceAll(m[1], "&amp;", "&"))
		if err != nil {
			return err
		}
		answer, err := s.captcha(ctx, hoster.Captcha{Kind: hoster.Image, Image: img, PageURL: p.url.String()})
		if err != nil {
			return err
		}
		v.Set(c.field, answer)
		if c.typeName != "" && v.Get("captchatype") == "" {
			v.Set("captchatype", c.typeName)
		}
		return nil
	}
	if klAsksToProceed(pf) || !strings.Contains(strings.ToLower(pf.html), "captcha") {
		return errNoCaptcha
	}
	return fmt.Errorf("%w: a captcha KnightLoader cannot show", ErrHandOver)
}

// klAsksToProceed reports whether pf is the first step, whose only button
// says to proceed.
func klAsksToProceed(pf form) bool {
	return strings.Contains(strings.ToLower(text(pf.html)), "proceed")
}
