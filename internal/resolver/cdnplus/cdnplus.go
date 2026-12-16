// Package cdnplus is CDNPlus on the XFileSharing client, a video hoster
// whose player page plays an HLS stream from a packed script, which yt-dlp
// fetches. The player page moves to cdnplus.buzz, which counts as the same
// site.
package cdnplus

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is CDNPlus.
var Site = &xfs.Site{
	ID:        "cdnplus",
	Name:      "CDNPlus",
	Host:      "cdnplus.org",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/embed-%s.html",
}
