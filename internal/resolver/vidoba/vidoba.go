// Package vidoba is Vidoba on the XFileSharing client, a video hoster whose
// player page plays an HLS stream from a packed script, which yt-dlp
// fetches.
//
// The domains follow the VidrobaCom plugin of JDownloader (GPLv3).
package vidoba

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is Vidoba.
var Site = &xfs.Site{
	ID:        "vidoba",
	Name:      "Vidoba",
	Host:      "vidoba.org",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/embed-%s.html",
}
