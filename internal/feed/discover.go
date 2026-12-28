package feed

// A web page names its feeds in <link rel="alternate"> elements, so a blog's
// front page can be pasted instead of the feed address nobody can find.

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"golang.org/x/net/html"
)

// Found is one feed a web page names, ready to subscribe to. Label is the
// page's own name for it, which tells a posts feed from a comments feed where
// both carry the site's name as their title.
type Found struct {
	Subscription
	Label string `json:"label,omitempty"`
}

// maxDiscovered caps how many of a page's feeds are tried, since each one is
// a request to somebody else's server.
const maxDiscovered = 8

// maxAddress is the longest feed address or base taken from a page, twice what
// servers accept. Every link on the page is put together with the base.
const maxAddress = 16 << 10

// errWebPage is the reason a page that names no feed is not one itself.
var errWebPage = errors.New("this is a web page, and it names no feed")

// errNotAFeed is a web page where a feed was expected, which would otherwise
// parse into a feed without entries.
var errNotAFeed = errors.New("this is a web page, not a feed")

// feedLink is one feed a page names.
type feedLink struct {
	href, title string
}

// readPage fetches an address once and answers its body, and where it ended
// up after redirects, which a relative link on it resolves against.
func readPage(ctx context.Context, hc *http.Client, rawurl string) ([]byte, *url.URL, error) {
	resp, err := get(ctx, hc, rawurl)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, nil, err
	}
	return body, resp.Request.URL, nil
}

// isWebPage says whether a body is HTML rather than a feed. The content type
// is no help: plenty of servers send feeds as text/html.
func isWebPage(body []byte) bool {
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = false
	dec.CharsetReader = charsetReader
	for {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		switch tok := tok.(type) {
		case xml.Directive:
			if d := strings.ToLower(string(tok)); strings.HasPrefix(d, "doctype html") {
				return true
			}
		case xml.StartElement:
			switch strings.ToLower(tok.Name.Local) {
			case "html", "head", "body":
				return true
			}
			return false
		}
	}
}

// feedLinks lists the first maxDiscovered RSS and Atom feeds a page names, in
// page order and once each, as absolute http or https addresses.
func feedLinks(page *url.URL, body []byte) []feedLink {
	base, baseSet := page, false
	var out []feedLink
	z := html.NewTokenizer(bytes.NewReader(body))
	for len(out) < maxDiscovered {
		switch z.Next() {
		case html.ErrorToken:
			return out
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			if !hasAttr {
				continue
			}
			attrs := map[string]string{}
			for more := true; more; {
				var k, v []byte
				k, v, more = z.TagAttr()
				attrs[string(k)] = string(v)
			}
			if len(attrs["href"]) > maxAddress {
				continue
			}
			switch string(name) {
			case "base":
				// Only the first <base> counts, as in a browser.
				if u, err := page.Parse(strings.TrimSpace(attrs["href"])); err == nil && !baseSet && attrs["href"] != "" {
					base, baseSet = u, true
				}
			case "link":
				if !isFeedLink(attrs["rel"], attrs["type"]) {
					continue
				}
				u, err := base.Parse(strings.TrimSpace(attrs["href"]))
				if err != nil || attrs["href"] == "" || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
					continue
				}
				u.Fragment = ""
				href := u.String()
				if !containsHref(out, href) {
					out = append(out, feedLink{href: href, title: text(attrs["title"])})
				}
			}
		}
	}
	return out
}

func isFeedLink(rel, typ string) bool {
	alternate := false
	for _, r := range strings.Fields(strings.ToLower(rel)) {
		alternate = alternate || r == "alternate"
	}
	media, _, err := mime.ParseMediaType(typ)
	return alternate && err == nil && (media == "application/rss+xml" || media == "application/atom+xml")
}

func containsHref(links []feedLink, href string) bool {
	for _, l := range links {
		if l.href == href {
			return true
		}
	}
	return false
}

// discover fetches the feeds a page names, side by side, and keeps those that
// answer as feeds, in page order. With none left it answers why the first
// one failed, or errWebPage for a page that names none.
func discover(ctx context.Context, hc *http.Client, page *url.URL, body []byte) ([]Found, error) {
	links := feedLinks(page, body)
	if len(links) == 0 {
		return nil, errWebPage
	}
	feeds := make([]*Found, len(links))
	errs := make([]error, len(links))
	var wg sync.WaitGroup
	for i, l := range links {
		wg.Go(func() {
			f, err := fetch(ctx, hc, l.href)
			if err != nil {
				errs[i] = err
				return
			}
			feeds[i] = &Found{Subscription: Subscription{URL: l.href, Kind: KindRSS, Title: f.Title}, Label: l.title}
		})
	}
	wg.Wait()
	var out []Found
	for _, f := range feeds {
		if f != nil {
			out = append(out, *f)
		}
	}
	if len(out) == 0 {
		return nil, errors.Join(errors.New("the page names a feed at "+links[0].href+", but it could not be read"), errs[0])
	}
	return out, nil
}
