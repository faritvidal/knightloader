// Package onevid is 1VID on the XFileSharing client, a video hoster whose
// player page plays an HLS stream from a packed script, which yt-dlp
// fetches.
package onevid

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is 1VID.
var Site = &xfs.Site{
	ID:        "onevid",
	Name:      "1VID",
	Host:      "1vid.xyz",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/embed-%s.html",
}
