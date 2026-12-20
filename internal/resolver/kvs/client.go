package kvs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// maxPage caps how much of a video page is read. The pages run to some
// 200 KB, most of it thumbnails of other videos.
const maxPage = 4 << 20

// Client reads the video pages of the sites for the video behind them.
type Client struct {
	hc    *http.Client
	sites index
	// videoAPI is where the videos a site relays from ok.ru are asked for.
	videoAPI string
}

// NewClient reads the pages of sites, Sites outside tests, through hc.
func NewClient(sites []*Site, hc *http.Client) *Client {
	return &Client{hc: hc, sites: newIndex(sites), videoAPI: defaultVideoAPI}
}

// visit is one look at a video page, with the cookies the site hands out on
// the way.
type visit struct {
	hc   *http.Client
	site *Site
}

func (c *Client) visit(s *Site) *visit {
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar
	return &visit{hc: &hc, site: s}
}

// get reads the page at link and where it ended up after redirects.
func (v *visit) get(ctx context.Context, link, referer string) (string, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return "", nil, err
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := v.hc.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return "", nil, err
	}
	at := resp.Request.URL
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return "", nil, hoster.Gone(v.site.Name())
	case resp.StatusCode != http.StatusOK:
		return "", nil, fmt.Errorf("%s: the video page answered %d", v.site.Name(), resp.StatusCode)
	case notFoundURL.MatchString(at.Path):
		// A deleted video's page sends the visitor to the start page.
		return "", nil, hoster.Gone(v.site.Name())
	}
	return string(b), at, nil
}

// open reads the video page at link, and the site's own embed page in its
// place when the page shows the player in one.
func (v *visit) open(ctx context.Context, link string) (video, string, error) {
	body, at, err := v.get(ctx, link, "")
	if err != nil {
		return video{}, "", err
	}
	if msg := private(body); msg != "" {
		return video{}, "", &hoster.Refusal{Reason: core.ReasonSignInRequired, Msg: v.site.Name() + ": " + msg}
	}
	if gonePattern.MatchString(body) {
		return video{}, "", hoster.Gone(v.site.Name())
	}
	vid := readVideo(body, at)
	if vid.embed == "" {
		return vid, at.String(), nil
	}
	body, embedAt, err := v.get(ctx, vid.embed, at.String())
	if err != nil {
		return video{}, "", err
	}
	inner := readVideo(body, embedAt)
	inner.title = vid.title
	return inner, embedAt.String(), nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock reads the video page for its qualities and hands on the best one
// that answers, with the page as the referer the site's servers look for.
func (c *Client) Unlock(ctx context.Context, link, _ string) (hoster.Link, error) {
	page, s := c.sites.page(link)
	if s == nil {
		return hoster.Link{}, fmt.Errorf("kvs: %s is not a link to a video", link)
	}
	v := c.visit(s)
	vid, at, err := v.open(ctx, page)
	if err != nil {
		return hoster.Link{}, err
	}
	if vid.relay != nil {
		if vid.streams, err = v.relayedStreams(ctx, c.videoAPI, vid.relay); err != nil {
			return hoster.Link{}, err
		}
	}
	if len(vid.streams) == 0 {
		return hoster.Link{}, fmt.Errorf("%s: the page shows no video KnightLoader can read", s.Name())
	}
	// A site keeps its best qualities for members on some videos, and their
	// links then answer with an error page.
	link, size, err := v.firstAnswering(ctx, vid.streams, at)
	if err != nil {
		return hoster.Link{}, err
	}
	l := hoster.Link{URL: link, Size: size, Name: fileName(vid.title), Headers: map[string]string{"Referer": at}}
	if cookies := v.cookies(l.URL); cookies != "" {
		l.Headers["Cookie"] = cookies
	}
	return l, nil
}

// errStream is a quality whose link brings a playlist of pieces rather than
// the video.
var errStream = errors.New("the video answered with a playlist of pieces")

// firstAnswering is the first of streams whose link brings the video, and its
// size when the answer says.
func (v *visit) firstAnswering(ctx context.Context, streams []stream, referer string) (string, int64, error) {
	last := errStream
	for _, st := range streams {
		if st.hls {
			continue
		}
		size, at, err := v.probe(ctx, st.url, referer)
		if err == nil && v.site.Browser {
			return at, size, nil
		}
		if err == nil {
			return st.url, size, nil
		}
		if !errors.Is(err, errStream) {
			last = err
		}
	}
	if last == errStream {
		return "", 0, &hoster.Refusal{Reason: core.ReasonUnsupportedPlayer,
			Msg: v.site.Name() + ": the video only comes as a stream in pieces, which KnightLoader's own client does not put together"}
	}
	return "", 0, fmt.Errorf("%s: none of the video's qualities answered: %w", v.site.Name(), last)
}

// probe asks for the first bytes of link and reports the size of the video
// behind it and where link led.
func (v *visit) probe(ctx context.Context, link, referer string) (int64, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Referer", referer)
	req.Header.Set("Range", "bytes=0-15")
	resp, err := v.hc.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	head := make([]byte, 16)
	n, _ := io.ReadFull(resp.Body, head)
	mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	switch {
	case resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent:
		return 0, "", fmt.Errorf("the video answered %d", resp.StatusCode)
	case strings.Contains(mt, "mpegurl") || strings.HasPrefix(string(head[:n]), "#EXTM3U"):
		return 0, "", errStream
	case mt == "text/html" || strings.HasPrefix(mt, "image/"):
		return 0, "", fmt.Errorf("the video answered with %s", mt)
	}
	if _, total, ok := strings.Cut(resp.Header.Get("Content-Range"), "/"); ok {
		n, _ := strconv.ParseInt(total, 10, 64)
		return n, resp.Request.URL.String(), nil
	}
	return max(resp.ContentLength, 0), resp.Request.URL.String(), nil
}

// cookies is the Cookie header the visit's cookies make for link.
func (v *visit) cookies(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	var out []string
	for _, ck := range v.hc.Jar.Cookies(u) {
		out = append(out, ck.Name+"="+ck.Value)
	}
	return strings.Join(out, "; ")
}

// name reads the video page at link for the file name the video is saved
// under.
func (c *Client) name(ctx context.Context, link string) (string, error) {
	page, s := c.sites.page(link)
	if s == nil {
		return "", fmt.Errorf("kvs: %s is not a link to a video", link)
	}
	vid, _, err := c.visit(s).open(ctx, page)
	return fileName(vid.title), err
}
