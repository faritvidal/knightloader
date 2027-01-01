package ytdlp

// Some sites play their videos in a player of their own that yt-dlp has no
// extractor for, although the stream behind it is plain HLS that yt-dlp
// fetches well. For those sites the backend asks the site for the stream's
// address first and hands yt-dlp that address with the video's title and id,
// since yt-dlp would name the bare stream after its playlist file ("master").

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
	"strings"
	"time"
	"unicode"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// player is one site whose embed links are turned into a stream this way.
type player struct {
	// code picks the video's code out of an embed link, and answers "" for
	// any other page of the site, which yt-dlp gets as it is.
	code func(u *url.URL) string
	// stream asks the site for the stream behind code. page is the embed
	// link.
	stream func(ctx context.Context, c *http.Client, page *url.URL, code string) (embedded, error)
}

// players are the sites handled this way, by host.
var players = map[string]player{
	"playmate.to": {code: embedCode, stream: playmateStream},
}

// embedded is the stream behind an embed link.
type embedded struct {
	url string
	// title and id are what yt-dlp is told the video is called, for the
	// output template and the metadata alike. id is the site's code.
	title, id string
	// referer goes with every request yt-dlp makes for the stream, as the
	// site's own player sends it.
	referer string
}

// errEmbedGone is a site saying that no video goes by the code any more.
var errEmbedGone = errors.New("the site no longer has this video")

// errEmbedChanged is an answer that does not hold what the player script
// reads from it.
var errEmbedChanged = errors.New("the player API answered without a stream address, so the site has probably changed")

// errEmbedInside is a player on the internet naming a stream that is not.
var errEmbedInside = errors.New("the player API named a stream in the home network")

// embedTimeout bounds everything asked of the site for one link.
const embedTimeout = 30 * time.Second

// embedUserAgent is sent to the sites, some of which refuse a client that does
// not introduce itself the way a browser does.
const embedUserAgent = "Mozilla/5.0 (compatible; KnightLoader; +https://github.com/junkerderprovinz/knightloader)"

var embedClient = httpx.New(httpx.Options{Timeout: embedTimeout, Class: httpx.ClassYtdlp})

func (b *Backend) client() *http.Client {
	if b.Client != nil {
		return b.Client
	}
	return embedClient
}

// unwrap returns the stream behind rawurl when rawurl is an embed link of one
// of the players or a Vidara link. ok is false for every other link, and err, prefixed with
// the site, says why a player's link led to no stream.
func unwrap(ctx context.Context, c *http.Client, rawurl string) (s embedded, ok bool, err error) {
	u, err := url.Parse(rawurl)
	if err != nil {
		return embedded{}, false, nil
	}
	site := bareHost(u.Hostname())
	ctx, cancel := context.WithTimeout(ctx, embedTimeout)
	defer cancel()
	if p, known := players[site]; known {
		code := p.code(u)
		if code == "" {
			return embedded{}, false, nil
		}
		s, err = p.stream(ctx, c, u, code)
	} else {
		s, ok, err = vidaraStream(ctx, c, u)
		if !ok {
			return embedded{}, false, nil
		}
	}
	if err != nil {
		return embedded{}, true, fmt.Errorf("%s: %w", site, err)
	}
	return s, true, nil
}

// Stream is a video stream another backend found behind a site's player,
// such as the HLS playlist of a video hoster's embed page.
type Stream struct {
	URL string
	// Title and ID name the video, ID being the site's code for it.
	Title, ID string
	// Referer is the page the player is on, which the stream's servers want
	// to see.
	Referer string
}

// DownloadStream fetches s for taskID as Download fetches a link, named after
// the stream's title rather than its playlist file.
func (b *Backend) DownloadStream(taskID string, s Stream) {
	host := ""
	if u, err := url.Parse(s.Referer); err == nil {
		host = u.Hostname()
	}
	b.mu.Lock()
	b.url[taskID] = s.URL
	b.streams[taskID] = embedded{url: s.URL, title: videoTitle(s.Title, s.ID, host), id: s.ID, referer: s.Referer}
	b.mu.Unlock()
	b.launch(taskID, s.URL)
}

// streamOf is the stream a run of taskID for rawurl fetches: the one handed
// over with DownloadStream, the one found on the page, else the one behind a
// player's embed link (see unwrap).
func (b *Backend) streamOf(ctx context.Context, r *runState, taskID, rawurl string) (embedded, bool, error) {
	b.mu.Lock()
	s, handed := b.streams[taskID]
	b.mu.Unlock()
	if handed {
		return s, true, nil
	}
	if r.page != nil {
		return *r.page, true, nil
	}
	return unwrap(ctx, b.client(), rawurl)
}

var embedPath = regexp.MustCompile(`^/embed/([A-Za-z0-9_-]+)/?$`)

// embedCode reads the code out of an /embed/<code> path.
func embedCode(u *url.URL) string {
	if m := embedPath.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	return ""
}

// playmateStream asks playmate.to for the stream the way its player script
// does: a POST to /api/s with the code, answered with the address of an HLS
// master playlist in "sx". The title comes from the embed page, which also
// answers 404 for a code that does not exist.
func playmateStream(ctx context.Context, c *http.Client, page *url.URL, code string) (embedded, error) {
	body, err := playerPage(ctx, c, page)
	if err != nil {
		return embedded{}, err
	}
	stream, err := askPlayer(ctx, c, page, "/api/s", map[string]string{"c": code, "d": "desktop"}, "sx")
	if err != nil {
		return embedded{}, err
	}
	return embedded{url: stream, title: videoTitle(pageTitle(body), code, page.Hostname()), id: code, referer: siteRoot(page)}, nil
}

var vidaraPath = regexp.MustCompile(`^/[ev]/([A-Za-z0-9]{12})/?$`)

// vidaraMark is the link to Vidara that its player carries on every domain.
const vidaraMark = `aboutlink:"https://vidara.`

// vidaraStream asks Vidara for the stream behind a link. The hoster serves
// its videos on domains that come and go, so the player on the page tells it
// apart rather than the domain. ok is false when the page is another site's.
func vidaraStream(ctx context.Context, c *http.Client, link *url.URL) (s embedded, ok bool, err error) {
	m := vidaraPath.FindStringSubmatch(link.Path)
	if m == nil {
		return embedded{}, false, nil
	}
	code := m[1]
	page := &url.URL{Scheme: link.Scheme, Host: link.Host, Path: "/e/" + code}
	body, err := playerPage(ctx, c, page)
	if err != nil || !strings.Contains(body, vidaraMark) {
		return embedded{}, false, nil
	}
	stream, err := askPlayer(ctx, c, page, "/api/stream", map[string]any{
		"filecode": code, "device": "web", "codecs": []string{"av1", "h265"},
	}, "streaming_url")
	if err != nil {
		return embedded{}, true, err
	}
	return embedded{url: stream, title: videoTitle(pageTitle(body), code, page.Hostname()), id: code, referer: siteRoot(page)}, true, nil
}

func siteRoot(page *url.URL) string { return page.Scheme + "://" + page.Host + "/" }

// askPlayer posts question to a site's player API at path, as the player on
// page does, and returns the stream's address from the answer's field.
func askPlayer(ctx context.Context, c *http.Client, page *url.URL, path string, question any, field string) (string, error) {
	origin := page.Scheme + "://" + page.Host
	ctx = httpx.Confine(ctx, limitOf(ctx, origin))
	body, err := json.Marshal(question)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+path, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", embedUserAgent)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	req.Header.Set("Referer", page.String())
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", err
	}
	var ans map[string]any
	readable := json.Unmarshal(raw, &ans) == nil
	stream, _ := ans[field].(string)
	refusal, _ := ans["error"].(string)
	switch {
	case resp.StatusCode == http.StatusNotFound && refusal != "":
		return "", errEmbedGone
	case resp.StatusCode != http.StatusOK:
		// The number alone: the site's own word for it ("forbidden") would
		// file the failure as a missing login, which it is not.
		return "", fmt.Errorf("the player API refused the request (%d)", resp.StatusCode)
	case !readable || !webAddress(stream):
		return "", errEmbedChanged
	case scopeOf(ctx, stream) > limitOf(ctx, origin):
		return "", errEmbedInside
	}
	return stream, nil
}

var titleTag = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// pageTitle is the title of a page, "" when it has none.
func pageTitle(body string) string {
	m := titleTag.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return strings.Join(strings.Fields(html.UnescapeString(m[1])), " ")
}

// playerPage fetches the page a player is on.
func playerPage(ctx context.Context, c *http.Client, page *url.URL) (string, error) {
	ctx = httpx.Confine(ctx, limitOf(ctx, page.String()))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", embedUserAgent)
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return "", errEmbedGone
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("the embed page failed to load (%d)", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// webAddress reports whether s is an absolute http(s) address.
func webAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// maxTitleRunes keeps a file named after the title well inside a file name's
// limit.
const maxTitleRunes = 100

// videoTitle is what the stream is called: the page's title when it names the
// video, else the code. A title that is only the site's name or the code
// again names nothing.
func videoTitle(title, code, host string) string {
	t := plainTitle(title)
	site := bareHost(host)
	name, _, _ := strings.Cut(site, ".")
	if t == "" || strings.EqualFold(t, code) || strings.EqualFold(t, site) || strings.EqualFold(t, name) {
		return code
	}
	return t
}

// plainTitle puts a page title on one line of bounded length. The characters
// a file name cannot hold are left to yt-dlp, which replaces them in every
// title it saves a file under.
func plainTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxTitleRunes {
		s = strings.TrimSpace(string(r[:maxTitleRunes]))
	}
	// A trailing dot would run into the extension's.
	return strings.TrimRight(s, ". ")
}

// args are the flags that belong to the stream, for yt-dlp's command line.
// The title and id replace the ones yt-dlp reads off the playlist's address
// before anything is named or tagged, so the user's output template, the NFO
// and the embedded metadata all carry them.
func (s embedded) args() []string {
	return []string{
		"--add-header", "Referer:" + s.referer,
		"--replace-in-metadata", "title", ".+", replacement(s.title),
		"--replace-in-metadata", "id", ".+", replacement(s.id),
	}
}

// replacement escapes s for a regular expression's replacement, where yt-dlp
// reads a backslash as an escape.
func replacement(s string) string {
	return strings.ReplaceAll(s, `\`, `\\`)
}
