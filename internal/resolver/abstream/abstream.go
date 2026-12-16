// Package abstream is Abstream on the XFileSharing client, a video hoster
// whose file page plays an HLS stream, which yt-dlp fetches.
package abstream

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is Abstream.
var Site = &xfs.Site{
	ID:        "abstream",
	Name:      "Abstream",
	Host:      "abstream.to",
	NoCaptcha: true,
	Media:     xfs.Video,
}
