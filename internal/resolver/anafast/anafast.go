// Package anafast is AnaFast on the XFileSharing client, a video hoster
// whose player page plays an HLS stream from a packed script, which yt-dlp
// fetches.
package anafast

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is AnaFast.
var Site = &xfs.Site{
	ID:        "anafast",
	Name:      "AnaFast",
	Host:      "anafast.org",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/embed-%s.html",
}
