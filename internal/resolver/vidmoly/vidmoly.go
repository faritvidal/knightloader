// Package vidmoly is VidMoly on the XFileSharing client, a video hoster
// whose player page plays an HLS stream, which yt-dlp fetches. The player is
// read on vidmoly.net, where vidmoly.me only passes a visitor on.
//
// The domains follow the VidmolyTo plugin of JDownloader (GPLv3).
package vidmoly

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is VidMoly.
var Site = &xfs.Site{
	ID:        "vidmoly",
	Name:      "VidMoly",
	Host:      "vidmoly.net",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/embed-%s.html",
}
