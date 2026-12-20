// Package imgpv is IMGPV on the XFileSharing client, an image host whose
// file page shows the picture in full beside the thumbnails of others.
package imgpv

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is IMGPV.
var Site = &xfs.Site{
	ID:        "imgpv",
	Name:      "IMGPV",
	Host:      "imgpv.com",
	NoCaptcha: true,
	Media:     xfs.Picture,
	FreeConns: 1,
}
