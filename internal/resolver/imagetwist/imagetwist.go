// Package imagetwist is ImageTwist on the XFileSharing client, an image host
// whose file page shows the picture in full.
//
// The domains follow the ImagetwistCom plugin of JDownloader (GPLv3).
package imagetwist

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is ImageTwist.
var Site = &xfs.Site{
	ID:        "imagetwist",
	Name:      "ImageTwist",
	Host:      "imagetwist.com",
	NoCaptcha: true,
	Media:     xfs.Picture,
}
