// Package fastream is Fastream on the XFileSharing client, a video hoster
// whose file page asks the visitor to wait five seconds and go on to the
// video, which then plays an HLS stream that yt-dlp fetches.
package fastream

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is Fastream.
var Site = &xfs.Site{
	ID:        "fastream",
	Name:      "Fastream",
	Host:      "fastream.to",
	NoCaptcha: true,
	Media:     xfs.Video,
}
