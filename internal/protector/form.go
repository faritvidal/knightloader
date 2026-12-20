package protector

import (
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

type input struct {
	name, value, typ string
}

// form is one HTML form with what it would send. html is its markup, which
// the captcha and password checks read.
type form struct {
	id, action, method string
	inputs             []input
	html               string
}

// values is what the browser would send for f with nothing typed in: every
// named field but the submit buttons and image buttons, which count only
// for the one clicked.
func (f form) values() url.Values {
	v := url.Values{}
	for _, in := range f.inputs {
		switch in.typ {
		case "submit", "image", "button", "reset":
			continue
		}
		if in.name != "" {
			v.Set(in.name, in.value)
		}
	}
	return v
}

func (f form) has(name string) bool {
	for _, in := range f.inputs {
		if in.name == name {
			return true
		}
	}
	return false
}

func (f form) inputOfType(typ string) (input, bool) {
	for _, in := range f.inputs {
		if in.typ == typ {
			return in, true
		}
	}
	return input{}, false
}

// forms reads every form of body.
func forms(body string) []form {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil
	}
	var out []form
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" {
			f := form{id: attr(n, "id"), action: attr(n, "action"), method: attr(n, "method")}
			collect(n, &f)
			var b strings.Builder
			_ = html.Render(&b, n)
			f.html = b.String()
			out = append(out, f)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

func collect(n *html.Node, f *form) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			switch c.Data {
			case "input":
				typ := strings.ToLower(attr(c, "type"))
				if typ == "" {
					typ = "text"
				}
				f.inputs = append(f.inputs, input{name: attr(c, "name"), value: attr(c, "value"), typ: typ})
			case "button":
				f.inputs = append(f.inputs, input{name: attr(c, "name"), value: attr(c, "value"), typ: "button"})
			case "textarea", "select":
				f.inputs = append(f.inputs, input{name: attr(c, "name"), typ: c.Data})
			}
		}
		collect(c, f)
	}
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// The widget captchas, found by the element each vendor's script fills.
var widgets = []struct {
	kind  hoster.CaptchaKind
	class string
	field string
}{
	{hoster.Turnstile, "cf-turnstile", "cf-turnstile-response"},
	{hoster.HCaptcha, "h-captcha", "h-captcha-response"},
	{hoster.Recaptcha, "g-recaptcha", "g-recaptcha-response"},
}

var siteKeyAttr = regexp.MustCompile(`data-sitekey\s*=\s*["']([^"']+)["']`)

// widgetIn finds a widget captcha in markup and returns its key and the
// field its answer goes in.
func widgetIn(markup string) (kind hoster.CaptchaKind, siteKey, field string, ok bool) {
	for _, w := range widgets {
		i := strings.Index(markup, w.class)
		if i < 0 {
			continue
		}
		// The key sits on the same element, which starts a little before the
		// class.
		start := strings.LastIndex(markup[:i], "<")
		if start < 0 {
			start = 0
		}
		end := strings.Index(markup[i:], ">")
		if end < 0 {
			continue
		}
		if m := siteKeyAttr.FindStringSubmatch(markup[start : i+end]); m != nil {
			return w.kind, m[1], w.field, true
		}
	}
	return "", "", "", false
}

var tagStrip = regexp.MustCompile(`<[^>]*>`)

// text is markup reduced to its words, for a title.
func text(markup string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagStrip.ReplaceAllString(markup, " "))), " ")
}
