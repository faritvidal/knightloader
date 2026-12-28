package xfs

import (
	"html"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	// packed is a script squeezed by Dean Edwards' packer, which most video
	// templates hide their player's setup in: the source with its words
	// numbered, the base, the count and the words.
	packed    = regexp.MustCompile(`(?s)\}\s*\(\s*'((?:\\.|[^'\\])*)'\s*,\s*(\d+)\s*,\s*(\d+)\s*,\s*'((?:\\.|[^'\\])*)'\.split\(\s*'\|'\s*\)`)
	packedRef = regexp.MustCompile(`\b\w+\b`)

	sourceList  = regexp.MustCompile(`(?s)["']?sources["']?\s*:\s*\[(.*?)\]`)
	sourceEntry = regexp.MustCompile(`(?s)\{[^{}]*\}|["'][^"']+["']`)
	sourceFile  = regexp.MustCompile(`["']?(?:file|src)["']?\s*:\s*["']([^"']+)["']`)
	sourceLabel = regexp.MustCompile(`["']?(?:label|res)["']?\s*:\s*["']?([^"',}]*)`)
	sourceTag   = regexp.MustCompile(`(?is)<(?:source|video)\b[^>]*>`)
	// A player that names its stream outside a sources list, as a file
	// address with the extension of a video or a playlist.
	looseStream = regexp.MustCompile(`["']((?:https?:)?/[^"'<>\s]+?\.(?:mp4|m3u8)(?:\?[^"'<>\s]*)?)["']`)
	digits      = regexp.MustCompile(`(\d+)p?$`)

	titleTag  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	ogTitle   = regexp.MustCompile(`(?i)<meta\s+(?:property|name)="og:title"\s+content="([^"]*)"`)
	heading   = regexp.MustCompile(`(?is)<h[1-3]\b[^>]*>\s*([^<>]+?)\s*</h[1-3]>`)
	curName   = regexp.MustCompile(`var\s+curFileName\s*=\s*"([^"]+)"`)
	nameNoise = regexp.MustCompile(`(?i)^(?:watch|download)\s+|^loading\.*$|^(?:no title|untitled|video player|play video|embed|disable sandbox to play the video)$`)

	// titleSeparators part a page title from the site name after it.
	titleSeparators = []string{" - ", " | ", " \u2013 ", " \u2014 "}
)

// maxUnpacked caps what the packed scripts of one page come to. A script can
// repeat a long word any number of times in a few bytes.
const maxUnpacked = maxPage

// unpack returns the scripts the packer squeezed in body, as they run.
func unpack(body string) []string {
	var out []string
	left := maxUnpacked
	for _, m := range packed.FindAllStringSubmatch(body, -1) {
		base, err := strconv.Atoi(m[2])
		if err != nil || base < 2 || base > len(packedDigits) {
			continue
		}
		words := strings.Split(m[4], "|")
		src := strings.NewReplacer(`\'`, `'`, `\\`, `\`).Replace(m[1])
		left -= len(src)
		script := packedRef.ReplaceAllStringFunc(src, func(w string) string {
			n, ok := packedNumber(w, base, len(words))
			if !ok || words[n] == "" || left < 0 {
				return w
			}
			left -= len(words[n])
			return words[n]
		})
		if left < 0 {
			break
		}
		out = append(out, script)
	}
	return out
}

const packedDigits = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// packedNumber reads w as the packer writes the number of one of count words
// in base.
func packedNumber(w string, base, count int) (int, bool) {
	n := 0
	for _, r := range w {
		d := strings.IndexRune(packedDigits[:base], r)
		if d < 0 {
			return 0, false
		}
		if n = n*base + d; n >= count {
			return 0, false
		}
	}
	return n, n < count
}

// source is one of the player's streams and the height it names.
type source struct {
	url     string
	quality int
}

// readPlayer finds what the player on a page at pageURL plays: the best of
// the streams its sources list, or the one stream it names elsewhere.
func readPlayer(body, pageURL string) (Stream, bool) {
	scripts := append([]string{body}, unpack(body)...)
	var all []source
	for _, s := range scripts {
		all = append(all, sources(s)...)
	}
	if len(all) == 0 {
		for _, s := range scripts {
			for _, m := range looseStream.FindAllStringSubmatch(s, -1) {
				all = append(all, source{url: m[1]})
			}
		}
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		return Stream{}, false
	}
	var best *Stream
	quality := -1
	for _, src := range all {
		u, err := base.Parse(html.UnescapeString(strings.ReplaceAll(src.url, `\/`, `/`)))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.HasSuffix(strings.ToLower(u.Path), ".mpd") {
			continue
		}
		hls := strings.Contains(strings.ToLower(u.Path), ".m3u8")
		// A file beats a stream of the same height, since the engine fetches
		// it without yt-dlp.
		if src.quality > quality || src.quality == quality && best.HLS && !hls {
			best, quality = &Stream{URL: u.String(), HLS: hls, Referer: pageURL}, src.quality
		}
	}
	if best == nil {
		return Stream{}, false
	}
	return *best, true
}

// sources reads the sources lists of a jwplayer or Video.js setup and the
// address of a video element or its source tags.
func sources(script string) []source {
	var out []source
	for _, list := range sourceList.FindAllStringSubmatch(script, -1) {
		for _, e := range sourceEntry.FindAllString(list[1], -1) {
			if !strings.HasPrefix(e, "{") {
				out = append(out, source{url: strings.Trim(e, `"'`)})
				continue
			}
			f := sourceFile.FindStringSubmatch(e)
			if f == nil {
				continue
			}
			src := source{url: f[1]}
			if l := sourceLabel.FindStringSubmatch(e); l != nil {
				src.quality = height(l[1])
			}
			out = append(out, src)
		}
	}
	for _, tag := range sourceTag.FindAllString(script, -1) {
		a := attrs(tag)
		if a["src"] == "" {
			continue
		}
		src := source{url: a["src"]}
		for _, k := range []string{"size", "res", "label", "data-quality"} {
			if q := height(a[k]); q > 0 {
				src.quality = q
				break
			}
		}
		out = append(out, src)
	}
	return out
}

// height reads a quality label such as "720p" or "1080", 0 for one that
// names no height.
func height(label string) int {
	m := digits.FindStringSubmatch(strings.TrimSpace(label))
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// pageTitle is what a video page calls the video, "" when it names nothing.
func pageTitle(body string, site *Site) string {
	for _, p := range []*regexp.Regexp{curName, ogTitle, titleTag, heading} {
		m := p.FindStringSubmatch(body)
		if m == nil {
			continue
		}
		if t := plainTitle(m[1], site); t != "" {
			return t
		}
	}
	return ""
}

// maxTitle is longer than any file name and keeps the search below short.
const maxTitle = 1000

// plainTitle cuts the site's name off a page's title.
func plainTitle(t string, site *Site) string {
	t = strings.Join(strings.Fields(html.UnescapeString(t)), " ")
	if len(t) > maxTitle {
		t = strings.ToValidUTF8(t[:maxTitle], "")
	}
	label, _, _ := strings.Cut(site.Host, ".")
	name := strings.ToLower(strings.ReplaceAll(site.Name, " ", ""))
	for _, sep := range titleSeparators {
		for i := strings.Index(t, sep); i >= 0; {
			tail := strings.ToLower(strings.ReplaceAll(t[i+len(sep):], " ", ""))
			if strings.Contains(tail, name) || strings.Contains(tail, label) {
				t = strings.TrimSpace(t[:i])
				break
			}
			next := strings.Index(t[i+len(sep):], sep)
			if next < 0 {
				break
			}
			i += len(sep) + next
		}
	}
	t = strings.TrimSpace(nameNoise.ReplaceAllString(t, ""))
	if strings.EqualFold(t, site.Name) || strings.EqualFold(t, site.Host) {
		return ""
	}
	return strings.TrimRight(t, ". ")
}

// trimExt is name without the extension of a video or picture.
func trimExt(name string) string {
	if mediaExt[strings.ToLower(path.Ext(name))] {
		return strings.TrimSuffix(name, path.Ext(name))
	}
	return name
}
