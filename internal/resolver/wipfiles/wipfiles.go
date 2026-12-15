// Package wipfiles is WipFiles on the XFileSharing client. Its pages are
// the script's own templates: the second form counts down a minute and asks
// for a reCAPTCHA.
//
// The settings follow the WipFilesNet plugin of JDownloader (GPLv3).
package wipfiles

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is WipFiles. Its downloads take two connections.
var Site = &xfs.Site{
	ID:           "wipfiles",
	Name:         "WipFiles",
	Host:         "wipfiles.net",
	OwnLogin:     true,
	FreeConns:    2,
	PremiumConns: 2,
}
