// Package vidhide is VidHide on the XFileSharing client, a video hoster
// under many domains whose player plays an HLS stream, which yt-dlp fetches.
// The player is read on vidhideplus.com, which passes it on to the mirror of
// the day.
//
// The domains follow the VidhideCom plugin of JDownloader (GPLv3).
package vidhide

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is VidHide.
var Site = &xfs.Site{
	ID:        "vidhide",
	Name:      "VidHide",
	Host:      "vidhideplus.com",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/embed/%s",
}
