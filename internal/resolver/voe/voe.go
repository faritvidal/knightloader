// Package voe is VOE on the XFileSharing client, a video hoster whose player
// page sends the browser on to a mirror domain and keeps the player's
// settings encoded there.
package voe

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is VOE.
var Site = &xfs.Site{
	ID:        "voe",
	Name:      "VOE",
	Host:      "voe.sx",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/e/%s",
	Play:      play,
}

var settings = regexp.MustCompile(`(?s)<script type="application/json">\s*(\[.*?\])\s*</script>`)

// notBase64 are the marks the encoding scatters through the text, which
// change from time to time but never use the base64 alphabet.
var notBase64 = regexp.MustCompile(`[^A-Za-z0-9+/=]`)

// play reads the player's settings, which are rot13, base64, shifted by
// three, reversed and base64 again, with marks scattered through.
func play(_ context.Context, body, _ string, _ xfs.Fetch) (xfs.Stream, error) {
	m := settings.FindStringSubmatch(body)
	var parts []string
	if m == nil || json.Unmarshal([]byte(m[1]), &parts) != nil || len(parts) == 0 {
		return xfs.Stream{}, xfs.ErrNoPlayer
	}
	b, err := base64.StdEncoding.DecodeString(notBase64.ReplaceAllString(rot13(parts[0]), ""))
	if err != nil {
		return xfs.Stream{}, xfs.ErrNoPlayer
	}
	for i := range b {
		b[i] -= 3
	}
	slices.Reverse(b)
	if b, err = base64.StdEncoding.DecodeString(string(b)); err != nil {
		return xfs.Stream{}, xfs.ErrNoPlayer
	}
	var player struct {
		Title  string `json:"title"`
		Source string `json:"source"`
	}
	if json.Unmarshal(b, &player) != nil || player.Source == "" {
		return xfs.Stream{}, xfs.ErrNoPlayer
	}
	return xfs.Stream{Title: player.Title, URL: player.Source, HLS: strings.Contains(player.Source, ".m3u8")}, nil
}

func rot13(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return 'a' + (r-'a'+13)%26
		case r >= 'A' && r <= 'Z':
			return 'A' + (r-'A'+13)%26
		}
		return r
	}, s)
}
