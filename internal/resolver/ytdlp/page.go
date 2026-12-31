package ytdlp

import (
	"context"
	"encoding/json"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	scriptObject = regexp.MustCompile(`\{[^{}]*\}`)
	sourceType   = regexp.MustCompile(`(?i)\btype["']?\s*:\s*["'](?:video/[\w.+-]+|application/(?:x-mpegurl|vnd\.apple\.mpegurl|dash\+xml))["']`)
	sourceFile   = regexp.MustCompile(`\b(?:src|file)["']?\s*:\s*["']([^"'\s]+)["']`)
	sourceHeight = regexp.MustCompile(`\b(?:label|res|height)["']?\s*:\s*["']?(\d{3,4})`)
	videoName    = regexp.MustCompile(`"@type"\s*:\s*"VideoObject"\s*,\s*"name"\s*:\s*("(?:[^"\\]|\\.)*")`)
)

// pageVideo reads the page at link for the sources its player is given in a
// script, which is where yt-dlp looks for a few players alone.
func (b *Backend) pageVideo(ctx context.Context, link string) (embedded, bool) {
	page, err := url.Parse(link)
	if err != nil {
		return embedded{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, embedTimeout)
	defer cancel()
	body, err := playerPage(ctx, b.client(), page)
	if err != nil {
		return embedded{}, false
	}
	file := bestSource(page, body)
	if file == "" || scopeOf(ctx, file) > limitOf(ctx, link) {
		return embedded{}, false
	}
	id := strings.TrimSuffix(path.Base(page.Path), path.Ext(page.Path))
	return embedded{url: file, title: videoTitle(nameOnPage(body, page), id, page.Hostname()), id: id, referer: link}, true
}

// bestSource is the address of the source with the most lines, and of the
// first one where the page does not say.
func bestSource(page *url.URL, body string) string {
	best, most := "", -1
	for _, object := range scriptObject.FindAllString(strings.ReplaceAll(body, `\/`, "/"), -1) {
		file := sourceFile.FindStringSubmatch(object)
		if file == nil || !sourceType.MatchString(object) {
			continue
		}
		u, err := page.Parse(file[1])
		if err != nil || !webAddress(u.String()) {
			continue
		}
		lines := 0
		if m := sourceHeight.FindStringSubmatch(object); m != nil {
			lines, _ = strconv.Atoi(m[1])
		}
		if lines > most {
			best, most = u.String(), lines
		}
	}
	return best
}

// nameOnPage is what the page's description for search engines calls the
// video, else the page's title without the site's name at its end.
func nameOnPage(body string, page *url.URL) string {
	if m := videoName.FindStringSubmatch(body); m != nil {
		var name string
		if json.Unmarshal([]byte(m[1]), &name) == nil && name != "" {
			return name
		}
	}
	title := pageTitle(body)
	site, _, _ := strings.Cut(bareHost(page.Hostname()), ".")
	for _, mark := range []string{" | ", " - "} {
		if i := strings.LastIndex(title, mark); i > 0 && strings.EqualFold(title[i+len(mark):], site) {
			return title[:i]
		}
	}
	return title
}
