// Package streamwish is StreamWish on the XFileSharing client, a video
// hoster under many domains whose player plays an HLS stream from a packed
// script, which yt-dlp fetches. The player is read on embedwish.com, which
// serves it where streamwish.com turns a plain client away.
//
// The domains follow the StreamwishCom plugin of JDownloader (GPLv3).
package streamwish

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is StreamWish.
var Site = &xfs.Site{
	ID:        "streamwish",
	Name:      "StreamWish",
	Host:      "embedwish.com",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/e/%s",
}
