package feed

// OPML is how feed readers and podcast apps hand their subscriptions to one
// another: a tree of outlines, each feed one with an xmlUrl. Folders mean
// nothing here and are read flat.

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

// maxOPML caps what is read of an OPML file.
const maxOPML = 4 << 20

// maxImport is how many feeds one OPML file may name, several times what the
// largest collections in feed readers hold. Each becomes a subscription that
// is polled from then on.
const maxImport = 2000

// ErrTooManyFeeds is an OPML file with more than maxImport feeds.
var ErrTooManyFeeds = fmt.Errorf("the file names more than %d feeds", maxImport)

// ErrNotOPML is a file that is not an OPML document at all.
var ErrNotOPML = errors.New("feed: this file is not an OPML subscription list")

// Outline is one feed of an OPML file.
type Outline struct {
	URL   string
	Title string
}

type opmlOutline struct {
	Attrs    []xml.Attr    `xml:",any,attr"`
	Children []opmlOutline `xml:"outline"`
}

// attr reads an attribute by name in any case: xmlUrl is often spelled
// xmlurl by hand-written files.
func (o opmlOutline) attr(name string) string {
	for _, a := range o.Attrs {
		if strings.EqualFold(a.Name.Local, name) {
			return a.Value
		}
	}
	return ""
}

// ReadOPML lists every feed an OPML file names, nested ones included, in
// file order. Duplicates and addresses nobody can fetch are kept: Import
// decides about those.
func ReadOPML(r io.Reader) ([]Outline, error) {
	var doc struct {
		XMLName xml.Name
		Body    struct {
			Outlines []opmlOutline `xml:"outline"`
		} `xml:"body"`
	}
	dec := xml.NewDecoder(io.LimitReader(r, maxOPML))
	dec.CharsetReader = charsetReader
	dec.Strict = false
	if err := dec.Decode(&doc); err != nil || !strings.EqualFold(doc.XMLName.Local, "opml") {
		return nil, ErrNotOPML
	}
	out := []Outline{}
	var walk func([]opmlOutline)
	walk = func(list []opmlOutline) {
		for _, o := range list {
			if u := strings.TrimSpace(o.attr("xmlUrl")); u != "" {
				title := text(o.attr("title"))
				if title == "" {
					title = text(o.attr("text"))
				}
				out = append(out, Outline{URL: u, Title: title})
			}
			walk(o.Children)
		}
	}
	walk(doc.Body.Outlines)
	if len(out) > maxImport {
		return nil, ErrTooManyFeeds
	}
	return out, nil
}

// Skipped counts the feeds of an import that were not added.
type Skipped struct {
	// Duplicates were subscribed already, or named twice in the file.
	Duplicates int `json:"duplicates"`
	// Unusable have an address that is not http or https.
	Unusable int `json:"unusable"`
}

// Import makes rows of the outlines that are not subscribed yet. A channel
// listing counts as its feed, so a YouTube channel followed for its older
// videos is not added a second time as its feed.
func Import(have []Subscription, outlines []Outline) ([]Subscription, Skipped) {
	known := map[string]bool{}
	for _, s := range have {
		known[sameAddress(s.URL)] = true
		if u, ok := FeedAddress(s); ok {
			known[sameAddress(u)] = true
		}
	}
	var added []Subscription
	var skipped Skipped
	for _, o := range outlines {
		row := Subscription{URL: o.URL, Kind: KindRSS, Title: o.Title}
		key := sameAddress(o.URL)
		switch {
		case row.Validate() != nil:
			skipped.Unusable++
		case known[key]:
			skipped.Duplicates++
		default:
			known[key] = true
			added = append(added, row)
		}
	}
	return added, skipped
}

// sameAddress is an address in the spelling two copies of it share: scheme
// and host are case-insensitive, the rest is not.
func sameAddress(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	return u.String()
}

// FeedAddress is the feed a subscription reads, if it has one: its own
// address for a feed, and the channel's or playlist's feed for a YouTube
// listing. A Mediathek search and another site's channel have none.
func FeedAddress(s Subscription) (string, bool) {
	raw := strings.TrimSpace(s.URL)
	switch s.Kind {
	case "", KindRSS:
		return raw, raw != ""
	case KindChannel:
		u, err := url.Parse(raw)
		if err != nil || !isYouTube(u) {
			return "", false
		}
		if list := u.Query().Get("list"); list != "" {
			return "https://www.youtube.com/feeds/videos.xml?playlist_id=" + url.QueryEscape(list), true
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && parts[0] == "channel" && channelID.MatchString(parts[1]) {
			return "https://www.youtube.com/feeds/videos.xml?channel_id=" + parts[1], true
		}
	}
	return "", false
}

// Export is the outlines for the subscriptions that have a feed address, each
// address once, and how many subscriptions have none.
func Export(subs []Subscription) (outlines []Outline, leftOut int) {
	seen := map[string]bool{}
	outlines = []Outline{}
	for _, s := range subs {
		u, ok := FeedAddress(s)
		if !ok {
			leftOut++
			continue
		}
		if seen[sameAddress(u)] {
			continue
		}
		seen[sameAddress(u)] = true
		title := text(s.Title)
		if title == "" {
			title = strings.TrimSpace(s.URL)
		}
		outlines = append(outlines, Outline{URL: u, Title: title})
	}
	return outlines, leftOut
}

// WriteOPML writes an OPML 2.0 document listing the outlines.
func WriteOPML(w io.Writer, title string, created time.Time, outlines []Outline) error {
	type outline struct {
		Type   string `xml:"type,attr"`
		Text   string `xml:"text,attr"`
		Title  string `xml:"title,attr"`
		XMLURL string `xml:"xmlUrl,attr"`
	}
	doc := struct {
		XMLName xml.Name `xml:"opml"`
		Version string   `xml:"version,attr"`
		Head    struct {
			Title   string `xml:"title"`
			Created string `xml:"dateCreated"`
		} `xml:"head"`
		Body []outline `xml:"body>outline"`
	}{Version: "2.0"}
	doc.Head.Title = title
	doc.Head.Created = created.UTC().Format(time.RFC1123Z)
	for _, o := range outlines {
		doc.Body = append(doc.Body, outline{Type: "rss", Text: o.Title, Title: o.Title, XMLURL: o.URL})
	}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}
