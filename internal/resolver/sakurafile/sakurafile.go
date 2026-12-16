// Package sakurafile is SakuraFile on the XFileSharing client. Its pages
// are the script's own: the second form counts down and asks for a
// reCAPTCHA.
//
// The connections follow the SakurafileCom plugin of JDownloader (GPLv3).
package sakurafile

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is SakuraFile. It serves every download over one connection, and a
// free one without resume.
var Site = &xfs.Site{
	ID:           "sakurafile",
	Name:         "SakuraFile",
	Host:         "sakurafile.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
}
