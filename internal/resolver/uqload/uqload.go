// Package uqload is Uqload on the XFileSharing client, a video hoster whose
// file page plays an HLS stream, which yt-dlp fetches.
//
// The domains follow the UqloadCom plugin of JDownloader (GPLv3).
package uqload

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is Uqload.
var Site = &xfs.Site{
	ID:        "uqload",
	Name:      "Uqload",
	Host:      "uqload.vc",
	NoCaptcha: true,
	Media:     xfs.Video,
}
