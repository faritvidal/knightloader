package protector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/cnl"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// filecrypt reads a Filecrypt folder. Past its password and captcha the page
// offers the links three ways, tried in this order: the Click'n'Load form,
// which needs nothing more from the site; the DLC download; and one redirect
// per link, which costs a request each.
type filecrypt struct{}

var (
	filecryptHosts = map[string]bool{"filecrypt.cc": true, "filecrypt.co": true, "filecrypt.to": true}
	filecryptPath  = regexp.MustCompile(`^/Container/[A-Za-z0-9]{6,20}(\.html)?$`)

	fcPasswordPrompt = regexp.MustCompile(`(?i)>\s*(?:Passwort erforderlich|Password required)\s*<`)
	fcSecurityPrompt = regexp.MustCompile(`(?i)>\s*(?:Sicherheitsüberprüfung|Security prompt)\s*<`)
	fcEmpty          = regexp.MustCompile(`(?i)>\s*(?:Dieser Ordner enthält keine Mirror|This folder contains no mirrors)`)
	fcTitle          = regexp.MustCompile(`(?s)<h2>(.*?)</h2>`)
	fcCaptchaImage   = regexp.MustCompile(`["']((?:https?://[^"']*)?/captcha/[^"']+)["']`)
	fcCNLPop         = regexp.MustCompile(`CNLPOP\(\s*'[^']*'\s*,\s*'([^']+)'\s*,\s*'([^']+)'`)
	fcDLC            = regexp.MustCompile(`DownloadDLC[^(]*\(\s*'([^']+)'`)
	fcLink           = regexp.MustCompile(`openLink[^(]*\(\s*'([^']+)'`)
	fcGoLink         = regexp.MustCompile(`["'](https?://[^/"']+/index\.php\?Action=[Gg]o[^"']+)["']`)

	// fcNotFound is what a browser is shown for a folder that is gone, where
	// a plain request gets a 404.
	fcNotFound = regexp.MustCompile(`(?i)<h2[^>]*>\s*<strong>\s*(?:Not Found|Nicht gefunden)\s*</strong>`)
)

func (filecrypt) match(u *url.URL) bool {
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	return filecryptHosts[host] && filecryptPath.MatchString(u.Path)
}

// fcPasswordFields are the names Filecrypt has given the password field.
var fcPasswordFields = []string{"pssw", "password__", "password"}

// maxCaptchaTries is how often a wrong captcha answer is followed by a new
// captcha before the page counts as not opened.
const maxCaptchaTries = 3

// maxLinks caps the single links fetched from one folder.
const maxLinks = 200

func (filecrypt) open(ctx context.Context, s *session, u *url.URL, _ string) (Folder, error) {
	page := *u
	if !strings.HasSuffix(page.Path, ".html") {
		page.Path += ".html"
	}
	page.RawQuery = ""
	p, err := s.get(ctx, page.String())
	if errors.Is(err, httpx.ErrBrowserCheck) && s.o.Browse != nil {
		return fcBrowse(ctx, s, page.String())
	}
	if err != nil {
		return Folder{}, err
	}
	if p.status == http.StatusNotFound || strings.HasPrefix(p.url.Path, "/404") || fcEmpty.MatchString(p.body) {
		return Folder{}, ErrOffline
	}
	if p.status != http.StatusOK {
		return Folder{}, fmt.Errorf("%w: the page answered %d", ErrHandOver, p.status)
	}
	f := Folder{Title: fcTitleOf(p.body)}
	s.pw.title = f.Title

	wrong := false
	for fcPasswordPrompt.MatchString(p.body) {
		pf, field, ok := fcPasswordForm(p.body)
		if !ok {
			return f, fmt.Errorf("%w: no password form", ErrHandOver)
		}
		pw, err := s.pw.next(ctx, wrong)
		if err != nil {
			return f, err
		}
		v := pf.values()
		v.Set(field, pw)
		if p, err = s.submit(ctx, p.url, pf, v); err != nil {
			return f, err
		}
		f.Password, wrong = pw, true
	}

	for try := 0; fcSecurityPrompt.MatchString(p.body) || strings.Contains(p.body, "circle.php"); try++ {
		if try == maxCaptchaTries {
			return f, ErrCaptcha
		}
		if p, err = fcCaptcha(ctx, s, p); err != nil {
			return f, err
		}
	}
	if f.Title == "" {
		f.Title = fcTitleOf(p.body)
	}

	if links, ok := fcClickNLoad(p.body); ok {
		f.Links = links
		return f, nil
	}
	if m := fcDLC.FindStringSubmatch(p.body); m != nil && s.o.OpenDLC != nil {
		if links, err := fcOpenDLC(ctx, s, p.url, m[1]); err == nil && len(links) > 0 {
			f.Links = links
			return f, nil
		}
	}
	ids := fcLink.FindAllStringSubmatch(p.body, -1)
	if len(ids) == 0 {
		return f, fmt.Errorf("%w: the page shows no links", ErrHandOver)
	}
	seen := map[string]bool{}
	for _, m := range ids {
		if seen[m[1]] || len(f.Links) == maxLinks {
			continue
		}
		seen[m[1]] = true
		if len(seen) > 1 {
			if err := s.wait(ctx); err != nil {
				return f, err
			}
		}
		link, err := fcFollow(ctx, s, p.url, m[1])
		if err != nil {
			return f, err
		}
		if link != "" {
			f.Links = append(f.Links, link)
		}
	}
	return f, nil
}

func fcTitleOf(body string) string {
	if m := fcTitle.FindStringSubmatch(body); m != nil {
		return text(m[1])
	}
	return ""
}

func fcPasswordForm(body string) (form, string, bool) {
	for _, f := range forms(body) {
		for _, name := range fcPasswordFields {
			if f.has(name) {
				return f, name, true
			}
		}
	}
	return form{}, "", false
}

// fcCaptcha answers the captcha on p and returns the page that follows.
func fcCaptcha(ctx context.Context, s *session, p *page) (*page, error) {
	var cf form
	found := false
	for _, f := range forms(p.body) {
		if strings.Contains(f.html, "captcha") || strings.Contains(f.html, "cform") {
			cf, found = f, true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("%w: no captcha form", ErrHandOver)
	}
	v := cf.values()
	if kind, key, field, ok := widgetIn(cf.html); ok {
		answer, err := s.captcha(ctx, hoster.Captcha{Kind: kind, SiteKey: key, PageURL: p.url.String()})
		if err != nil {
			return nil, err
		}
		v.Set(field, answer)
		// hCaptcha fills the reCAPTCHA field as well, and Filecrypt reads
		// that one.
		if kind == hoster.HCaptcha {
			v.Set("g-recaptcha-response", answer)
		}
		return s.submit(ctx, p.url, cf, v)
	}
	m := fcCaptchaImage.FindStringSubmatch(cf.html)
	if m == nil || strings.Contains(strings.ToLower(m[1]), "cutcaptcha") {
		return nil, fmt.Errorf("%w: a captcha KnightLoader cannot show", ErrHandOver)
	}
	src := strings.ReplaceAll(m[1], "&amp;", "&")
	img, err := s.image(ctx, p.url, src)
	if err != nil {
		return nil, err
	}
	if strings.Contains(src, "circle.php") {
		button, ok := cf.inputOfType("image")
		if !ok {
			return nil, fmt.Errorf("%w: the circle captcha has no button", ErrHandOver)
		}
		answer, err := s.captcha(ctx, hoster.Captcha{Kind: hoster.Click, Image: img, PageURL: p.url.String()})
		if err != nil {
			return nil, err
		}
		x, y, err := clickPoint(answer)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrCaptcha, err)
		}
		v.Set(button.name+".x", x)
		v.Set(button.name+".y", y)
		return s.submit(ctx, p.url, cf, v)
	}
	answer, err := s.captcha(ctx, hoster.Captcha{Kind: hoster.Image, Image: img, PageURL: p.url.String()})
	if err != nil {
		return nil, err
	}
	v.Set("recaptcha_response_field", answer)
	return s.submit(ctx, p.url, cf, v)
}

// clickPoint reads the answer to a click captcha, {"x":12,"y":34}, or the
// first point of several.
func clickPoint(answer string) (x, y string, err error) {
	var one struct{ X, Y int }
	if json.Unmarshal([]byte(answer), &one) == nil {
		return fmt.Sprint(one.X), fmt.Sprint(one.Y), nil
	}
	var many struct{ X, Y []int }
	if json.Unmarshal([]byte(answer), &many) == nil && len(many.X) > 0 && len(many.Y) > 0 {
		return fmt.Sprint(many.X[0]), fmt.Sprint(many.Y[0]), nil
	}
	return "", "", errors.New("the answer is no point on the picture")
}

// fcClickNLoad decrypts the links the page would hand to a Click'n'Load
// listener: a form with jk and crypted fields, or a CNLPOP call carrying the
// same two.
func fcClickNLoad(body string) ([]string, bool) {
	var jk, crypted string
	if m := fcCNLPop.FindStringSubmatch(body); m != nil {
		jk, crypted = "function f(){ return '"+m[1]+"';}", m[2]
	} else {
		for _, f := range forms(body) {
			if f.has("jk") && f.has("crypted") {
				v := f.values()
				jk, crypted = v.Get("jk"), v.Get("crypted")
				break
			}
		}
	}
	if jk == "" {
		return nil, false
	}
	links, err := cnl.DecryptCnL(jk, crypted)
	return links, err == nil && len(links) > 0
}

func fcOpenDLC(ctx context.Context, s *session, base *url.URL, id string) ([]string, error) {
	u, err := base.Parse("/DLC/" + url.PathEscape(id) + ".dlc")
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.hc.Do(req.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the DLC answered %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return nil, err
	}
	return s.o.OpenDLC(ctx, data)
}

// maxHops bounds the redirects between a link's button and the hoster.
const maxHops = 5

// fcFollow walks the redirects behind one link button to the address it
// leads to off Filecrypt. An advertisement in between yields "".
func fcFollow(ctx context.Context, s *session, base *url.URL, id string) (string, error) {
	next, err := base.Parse("/Link/" + url.PathEscape(id) + ".html")
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(id, "http://") || strings.HasPrefix(id, "https://") {
		if next, err = url.Parse(id); err != nil {
			return "", err
		}
	}
	for range maxHops {
		p, err := s.peek(ctx, next.String())
		if err != nil {
			return "", err
		}
		if fcSecurityPrompt.MatchString(p.body) {
			return "", fmt.Errorf("%w: a captcha in front of a single link", ErrHandOver)
		}
		target := p.location
		if target == "" {
			m := fcGoLink.FindStringSubmatch(p.body)
			if m == nil {
				return "", nil
			}
			target = strings.ReplaceAll(m[1], "&amp;", "&")
		}
		to, err := next.Parse(target)
		if err != nil {
			return "", nil
		}
		host := strings.TrimPrefix(strings.ToLower(to.Hostname()), "www.")
		if !filecryptHosts[host] {
			return to.String(), nil
		}
		if strings.Contains(to.Path, "usenet") {
			return "", nil
		}
		next = to
	}
	return "", nil
}

// fcBrowse has the person bring the folder up in a browser, past the browser
// check and whatever the folder asks, and reads the links from what that
// browser shows. Single links are left to the JDownloader backend, since
// their redirects cannot be read from inside a page.
func fcBrowse(ctx context.Context, s *session, raw string) (Folder, error) {
	gone := func(html string) bool { return fcNotFound.MatchString(html) || fcEmpty.MatchString(html) }
	ready := func(html string) bool {
		_, ok := fcClickNLoad(html)
		return ok || fcDLC.MatchString(html) || gone(html)
	}
	b, done, err := s.o.Browse(ctx, s.host, raw, ready)
	if err != nil {
		return Folder{}, err
	}
	defer done()
	if gone(b.HTML) {
		return Folder{}, ErrOffline
	}
	f := Folder{Title: fcTitleOf(b.HTML)}
	if links, ok := fcClickNLoad(b.HTML); ok {
		f.Links = links
		return f, nil
	}
	m := fcDLC.FindStringSubmatch(b.HTML)
	if m == nil || s.o.OpenDLC == nil {
		return f, fmt.Errorf("%w: the folder offers neither Click'n'Load nor a DLC KnightLoader can open", ErrHandOver)
	}
	u, err := b.URL.Parse("/DLC/" + url.PathEscape(m[1]) + ".dlc")
	if err != nil {
		return f, err
	}
	data, err := b.Fetch(ctx, u.String())
	if err != nil {
		return f, fmt.Errorf("%w: %w", ErrHandOver, err)
	}
	if f.Links, err = s.o.OpenDLC(ctx, data); err != nil {
		return f, fmt.Errorf("%w: %w", ErrHandOver, err)
	}
	return f, nil
}
