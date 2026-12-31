package ytdlp

// Listing a playlist is a separate probe from ProbeTitle because
// --flat-playlist changes what a single-video URL answers there. Here a
// failure costs nothing: the link is simply staged as it is.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// ErrPlaylistTooLarge is a listing over maxAnswer. It is refused rather than
// truncated, since half a JSON document does not parse.
var ErrPlaylistTooLarge = errors.New("ytdlp: this playlist listing is larger than this app will read")

// PlaylistEntry is one video a listing points at, with the title the listing
// already carries.
type PlaylistEntry struct {
	URL   string
	Title string
}

// Playlist is one --flat-playlist listing: the playlist's title and its
// videos in source order. A single-video URL yields no entries and no error.
type Playlist struct {
	Title   string
	Entries []PlaylistEntry
	// Dropped counts entries that cannot be staged: deleted videos, nested
	// playlists (a channel's tabs), or bare ids instead of URLs.
	Dropped int
	// Video is set when the link is one video yt-dlp can fetch, including
	// one its generic extractor found in a page's player.
	Video bool
}

// ProbePlaylist asks yt-dlp what a link lists without extracting any entry.
// --flat-playlist answers from the listing page alone, cheap enough for paste
// time, and -J prints one object carrying the playlist's own title.
//
// A URL that is not a playlist yields no entries, which the caller stages as
// a single link; every failure path ends in that same behaviour. The caller
// bounds ctx (app.ytdlpPlaylistTimeout).
func (b *Backend) ProbePlaylist(ctx context.Context, rawurl string) (Playlist, error) {
	args := []string{"--skip-download", "--no-warnings", "--flat-playlist", "-J"}
	jar := ""
	if SignInAllowed(ctx) {
		jar = b.session(rawurl)
	}
	if jar != "" {
		path, cleanup, err := writeCookieFile("", jar)
		defer cleanup()
		if err != nil {
			return Playlist{}, err
		}
		args = append(args, "--cookies", path)
	}
	args = append(args, b.ffmpegArgs()...)
	args = append(args, b.denoArgs()...)
	out, stderr, err := b.ask(ctx, args, rawurl)
	switch {
	case errors.Is(err, errTooLong):
		return Playlist{}, fmt.Errorf("%w: over %d bytes", ErrPlaylistTooLarge, maxAnswer)
	case err != nil:
		msg := errorLine(stderr)
		if msg == "" {
			msg = err.Error()
		}
		if notMine(msg) {
			if video, ok := b.pageVideo(httpx.Confine(ctx, limitOf(ctx, rawurl)), rawurl); ok {
				return Playlist{Title: video.title, Video: true}, nil
			}
		}
		return Playlist{}, fmt.Errorf("ytdlp: %s", msg)
	}
	return parsePlaylist(out)
}

// parsePlaylist reads one -J document.
func parsePlaylist(out []byte) (Playlist, error) {
	var raw struct {
		Type    string `json:"_type"`
		Title   string `json:"title"`
		Entries []struct {
			Type  string `json:"_type"`
			URL   string `json:"url"`
			Title string `json:"title"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return Playlist{}, fmt.Errorf("ytdlp: playlist listing returned unparseable data: %w", err)
	}
	pl := Playlist{Title: strings.TrimSpace(raw.Title)}
	// yt-dlp uses "multi_video" for one work in several parts, which is
	// handled like a playlist. Anything else lists nothing.
	if raw.Type != "playlist" && raw.Type != "multi_video" {
		pl.Video = raw.Type == "video" || raw.Type == ""
		return pl, nil
	}
	pl.Entries = make([]PlaylistEntry, 0, len(raw.Entries))
	for _, e := range raw.Entries {
		u := strings.TrimSpace(e.URL)
		// Nested playlists are not followed: a channel lists its tabs, and
		// recursing would stage its entire upload history.
		if e.Type == "playlist" || e.Type == "multi_video" || !addressable(u) {
			pl.Dropped++
			continue
		}
		pl.Entries = append(pl.Entries, PlaylistEntry{URL: u, Title: strings.TrimSpace(e.Title)})
	}
	return pl, nil
}

// addressable reports whether an entry is an http(s) URL. Some extractors
// list bare ids, which no backend could claim.
func addressable(raw string) bool {
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}
