// Package lulustream is LuluStream on the XFileSharing client, a video
// hoster whose player plays an HLS stream from a packed script, which yt-dlp
// fetches.
//
// The domains follow the LulustreamCom plugin of JDownloader (GPLv3).
package lulustream

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is LuluStream.
var Site = &xfs.Site{
	ID:        "lulustream",
	Name:      "LuluStream",
	Host:      "lulustream.com",
	NoCaptcha: true,
	Media:     xfs.Video,
}
