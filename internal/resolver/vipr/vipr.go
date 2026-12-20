// Package vipr is Vipr on the XFileSharing client, an image host whose file
// page shows the picture in full beside its thumbnail.
package vipr

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is Vipr.
var Site = &xfs.Site{
	ID:        "vipr",
	Name:      "Vipr",
	Host:      "vipr.im",
	NoCaptcha: true,
	Media:     xfs.Picture,
}
