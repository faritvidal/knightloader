// Package xvideosharing is XVideoSharing on the XFileSharing client, a video
// hoster built on the XFileSharing video script by its own makers. Its file
// pages are drawn in the browser, so the video is read from the player page,
// which plays an HLS stream that yt-dlp fetches.
package xvideosharing

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is XVideoSharing.
var Site = &xfs.Site{
	ID:        "xvideosharing",
	Name:      "XVideoSharing",
	Host:      "xvideosharing.com",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/embed-%s.html",
}
