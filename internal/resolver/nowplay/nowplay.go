// Package nowplay is NowPlay on the XFileSharing client, a video hoster
// whose file page plays an HLS stream from a packed script, which yt-dlp
// fetches.
package nowplay

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is NowPlay.
var Site = &xfs.Site{
	ID:        "nowplay",
	Name:      "NowPlay",
	Host:      "nowplay.to",
	NoCaptcha: true,
	Media:     xfs.Video,
}
