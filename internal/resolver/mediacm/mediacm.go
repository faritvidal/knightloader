// Package mediacm is media.cm on the XFileSharing client, a video hoster
// whose file page plays the uploaded file from a packed script. Its video
// download sits behind a browser check, so the file is taken from the
// player.
package mediacm

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is media.cm.
var Site = &xfs.Site{
	ID:        "mediacm",
	Name:      "media.cm",
	Host:      "media.cm",
	NoCaptcha: true,
	Media:     xfs.Video,
}
