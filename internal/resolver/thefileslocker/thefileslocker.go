// Package thefileslocker is TheFilesLocker on the XFileSharing client. Its
// file page names the file without a size and holds the free button only,
// and the page after it asks for a reCAPTCHA. The site answers on .net and
// sends links on .com there.
//
// The connections follow the ThefileslockerCom plugin of JDownloader (GPLv3).
package thefileslocker

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is TheFilesLocker.
var Site = &xfs.Site{
	ID:           "thefileslocker",
	Name:         "TheFilesLocker",
	Host:         "thefileslocker.net",
	OwnLogin:     true,
	FreeConns:    8,
	PremiumConns: 8,
}
