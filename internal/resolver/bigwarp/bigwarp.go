// Package bigwarp is BigWarp on the XFileSharing client, a video hoster. Its
// player plays a short advert, so the video comes through the script's own
// video download, which hands out the uploaded file in its best quality.
//
// The domains follow the BigwarpIo plugin of JDownloader (GPLv3).
package bigwarp

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is BigWarp.
var Site = &xfs.Site{
	ID:        "bigwarp",
	Name:      "BigWarp",
	Host:      "bigwarp.pro",
	NoCaptcha: true,
	Media:     xfs.Video,
	Original:  true,
}
