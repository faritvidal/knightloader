// Package vtube is vTube on the XFileSharing client, a video hoster whose
// file page plays an HLS stream from a packed script, which yt-dlp fetches.
//
// The domains follow the VtubeTo plugin of JDownloader (GPLv3).
package vtube

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is vTube.
var Site = &xfs.Site{
	ID:        "vtube",
	Name:      "vTube",
	Host:      "vtube.network",
	NoCaptcha: true,
	Media:     xfs.Video,
}
