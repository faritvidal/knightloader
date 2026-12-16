// Package streamruby is StreamRuby on the XFileSharing client, a video
// hoster whose file page plays an HLS stream from a packed script, which
// yt-dlp fetches. Its own video download asks for a captcha, so the stream
// is taken.
package streamruby

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is StreamRuby.
var Site = &xfs.Site{
	ID:        "streamruby",
	Name:      "StreamRuby",
	Host:      "streamruby.com",
	NoCaptcha: true,
	Media:     xfs.Video,
}
