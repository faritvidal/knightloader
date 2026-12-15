package xfs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Media is what a site hosts, when it is more than files.
type Media int

const (
	// Files is a file hoster, whose pages lead through the download forms.
	Files Media = iota
	// Video is a video hoster. Where the site offers the script's own video
	// download, the client takes the original file through it. Otherwise it
	// reads what the player plays: a file, or an HLS stream yt-dlp fetches.
	Video
	// Picture is an image host, whose page shows the picture in full.
	Picture
)

// base is what a site of the kind reads its pages with where its own
// patterns leave a field nil.
func (m Media) base() Patterns {
	p := Classic
	if m == Video {
		p.Gone = videoGone
		p.Link = slices.Concat([]*regexp.Regexp{directDownloadLink}, Classic.Link)
	}
	return p
}

var (
	// videoGone adds the words of the video templates to the script's.
	videoGone = regexp.MustCompile(Classic.Gone.String() + `|(?i)>\s*(?:File was deleted|Video not found|Video (?:is )?(?:removed|deleted|unavailable)|This video (?:has been|was) (?:removed|deleted)|File is no longer available)\b`)

	// directDownloadLink is the script's video download handing out the file.
	directDownloadLink = regexp.MustCompile(`href="(https?://[^"]+)"[^>]*>\s*(?:<i[^>]*>[^<]*</i>)?\s*Direct Download Link`)
)

// ErrNoStreams is a video that plays as an HLS stream while yt-dlp, which
// fetches those, is not running.
var ErrNoStreams = errors.New("the video plays as an HLS stream, which only yt-dlp fetches, and yt-dlp is not running")

// Stream is what a video site's player plays, or the picture an image host's
// page shows.
type Stream struct {
	// Title is what the page calls the video or picture, without an
	// extension.
	Title string
	URL   string
	// HLS is set for a playlist of segments, which yt-dlp fetches rather
	// than the engine.
	HLS bool
	// Referer is the page the player is on, which the site's video servers
	// want to see.
	Referer string
	// ID is the file's code.
	ID string
}

// FileName is the name the file is saved under: the title with the
// extension of the file the site serves, mp4 for a stream.
func (s Stream) FileName() string {
	ext := ".mp4"
	if u, err := url.Parse(s.URL); err == nil && !s.HLS && mediaExt[strings.ToLower(path.Ext(u.Path))] {
		ext = strings.ToLower(path.Ext(u.Path))
	}
	return s.Title + ext
}

var mediaExt = map[string]bool{
	".mp4": true, ".mkv": true, ".webm": true, ".avi": true, ".mov": true, ".flv": true, ".m4v": true,
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true,
}

// MediaDownloader is the Downloader of a video or picture site, which also
// takes what the player plays or the page shows.
type MediaDownloader interface {
	Downloader
	// HandoverStream starts the transfer of a player's stream: a file through
	// the engine under s.FileName with the player's page as its referer, and
	// an HLS playlist through yt-dlp. relink reads the player again for a
	// fresh address. Pause, Resume and Remove go to whichever took the task.
	// It returns ErrNoStreams for an HLS playlist while yt-dlp is not running.
	HandoverStream(taskID string, s Stream, conns int, relink func(context.Context) (Stream, error)) error
}

// mediaPath is a video's or picture's link: the file page, the player page
// under /e/ or /embed-, or the download page under /d/.
var mediaPath = regexp.MustCompile(`^/(?:e/|d/|v/|f/|embed/|embed-)?([A-Za-z0-9]{12})(?:-\d+x\d+)?(?:\.html)?(?:/[^/]*)?$`)

// openMedia reads the page of a video's or picture's link in s, the player
// page where the site has one apart. It returns the step that sends the form
// of the original's download where the site offers that, and the player's
// stream otherwise.
func (c *Client) openMedia(ctx context.Context, s *Session, link string) (*Page, error) {
	norm, ok := c.site.Normalize(link)
	if !ok {
		return nil, fmt.Errorf("%s is not a link to a file", link)
	}
	code := path.Base(norm)
	pageURL := c.base.String() + "/" + code
	if c.site.Player != "" {
		pageURL = c.base.String() + fmt.Sprintf(c.site.Player, code)
	}
	r, err := s.get(ctx, pageURL, "")
	switch {
	case err != nil:
		return nil, err
	case r.status == http.StatusNotFound || r.status == http.StatusGone:
		return nil, ErrGone
	case r.location != nil:
		return nil, fmt.Errorf("the video page sent the request on to %s", r.location.Host)
	}
	pg := readPage(r.body, c.pat)
	// A page that never names the code is another video's, which some sites
	// show for a code they do not know.
	if pg.gone || !strings.Contains(strings.ToLower(r.body), code) {
		return nil, ErrGone
	}
	if r.status != http.StatusOK {
		return nil, fmt.Errorf("the video page answered %d", r.status)
	}
	// The script's name for the file is cut short with an ellipsis on some
	// templates, where the page title still has it whole.
	name := pg.name
	if name == "" || strings.HasSuffix(name, "\u2026") {
		name = cmp.Or(pageTitle(r.body, c.site), name)
	}
	if c.site.Media == Picture {
		return picture(r.body, r.at, code, name)
	}
	if p, err := c.original(ctx, s, r.body, r.at, code); p != nil || err != nil {
		if p != nil && p.Name == "" && name != "" {
			p.Name = name
			if trimExt(name) == name {
				p.Name += ".mp4"
			}
		}
		return p, err
	}
	st, ok := readPlayer(r.body, r.at)
	if !ok {
		return &Page{Name: name, URL: r.at}, ErrNoPlayer
	}
	st.ID, st.Title = code, trimExt(name)
	if st.Title == "" {
		st.Title = code
	}
	return &Page{Name: st.FileName(), Direct: st.URL, Stream: &st, URL: r.at}, nil
}

// picture is the page of a picture's full size on an image host's page at
// pageURL. The full picture is named after the file's code, which sets it
// apart from the thumbnails beside it.
func picture(body, pageURL, code, name string) (*Page, error) {
	m := regexp.MustCompile(`["'](https?://[^"'<>\s]+/` + code + `\.(?:jpe?g|png|gif|webp|bmp))["']`).FindStringSubmatch(body)
	if m == nil {
		return &Page{Name: name, URL: pageURL}, ErrNoPlayer
	}
	st := Stream{Title: trimExt(name), URL: m[1], Referer: pageURL, ID: code}
	if st.Title == "" {
		st.Title = code
	}
	return &Page{Name: st.FileName(), Direct: st.URL, Stream: &st, URL: pageURL}, nil
}

// originalWait is how long the form of the video download wants before it
// goes in. Sent sooner, the script answers with a security error, which is
// why JDownloader waits as long.
const originalWait = 5 * time.Second

// downloadModes are the qualities the script's video download offers, best
// first: the original as uploaded, then the encodes from the highest down.
var downloadModes = []string{"o", "x", "h", "n", "l"}

// original is the step that sends the form for the video's best download,
// nil without an error when the page offers no download, or none that goes
// ahead without premium.
func (c *Client) original(ctx context.Context, s *Session, body, pageURL, code string) (*Page, error) {
	links := regexp.MustCompile(`["'](?:https?://[^"'/]+)?(/d/`+code+`_([a-z]))["']`).FindAllStringSubmatch(body, -1)
	calls := regexp.MustCompile(`download_video\('`+code+`','([a-z])','([^'"<>]+)'\)`).FindAllStringSubmatch(body, -1)
	var target string
	for _, mode := range downloadModes {
		for _, m := range links {
			if m[2] == mode && target == "" {
				target = m[1]
			}
		}
		for _, m := range calls {
			if m[1] == mode && target == "" {
				target = "/dl?op=download_orig&id=" + code + "&mode=" + mode + "&hash=" + url.QueryEscape(m[2])
			}
		}
	}
	if target == "" {
		return nil, nil
	}
	at, err := url.Parse(pageURL)
	if err == nil {
		at, err = at.Parse(target)
	}
	if err != nil {
		return nil, nil
	}
	r, err := s.get(ctx, at.String(), pageURL)
	if err != nil || r.location != nil || r.status != http.StatusOK {
		return nil, err
	}
	pg := readPage(r.body, c.pat)
	if pg.premiumOnly || pg.gone {
		return nil, nil
	}
	p := &Page{Name: pg.name, Size: pg.size, Countdown: max(pg.countdown, originalWait), URL: r.at, body: r.body, s: s}
	if pg.link != "" {
		p.Direct = pg.link
		return p, nil
	}
	f := pg.formWith("download_orig")
	if f == nil {
		f = pg.downloadForm(false)
	}
	if f == nil {
		return nil, nil
	}
	p.form = &Form{Op: f.Op, Action: f.Action, Fields: f.Fields, Password: f.Password, buttons: f.buttons, inner: f.inner}
	p.Captcha = captchaOf(p.form, r.at)
	if err := s.picture(ctx, p.Captcha); err != nil {
		return nil, err
	}
	return p, nil
}

// ErrNoPlayer is a page the client finds neither a download nor a player
// nor a picture on that it can read, which JDownloader may still read.
var ErrNoPlayer = errors.New("the page has neither a download nor a player nor a picture the client can read")
