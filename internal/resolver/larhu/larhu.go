// Package larhu is Larhu on the XFileSharing client, a video hoster whose
// player page plays an HLS stream from a packed script, which yt-dlp
// fetches.
package larhu

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is Larhu.
var Site = &xfs.Site{
	ID:        "larhu",
	Name:      "Larhu",
	Host:      "larhu.website",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/embed-%s.html",
}
