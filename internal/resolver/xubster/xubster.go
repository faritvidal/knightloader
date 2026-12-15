// Package xubster is Xubster on the XFileSharing client. Its pages are the
// script's own with the file page set among the premium plans, a free
// button named "Slow Download" and a picture captcha on the second form.
// Bigger files are kept for premium accounts.
//
// The connections follow the XubsterCom plugin of JDownloader (GPLv3).
package xubster

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is Xubster. A free download takes one connection, a premium one two.
var Site = &xfs.Site{
	ID:           "xubster",
	Name:         "Xubster",
	Host:         "xubster.com",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 2,
}
