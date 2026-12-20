// Package ezvn is EZVN on the XFileSharing client. Its file page names the
// file without a size and holds the free button only. The page after it asks
// for a Turnstile captcha, or turns a free visitor away from a file over the
// free size cap while still showing the form.
//
// The connections follow the EzvnNet plugin of JDownloader (GPLv3).
package ezvn

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is EZVN. A download takes as many connections as asked for.
var Site = &xfs.Site{
	ID:       "ezvn",
	Name:     "EZVN",
	Host:     "ezvn.net",
	OwnLogin: true,
}
