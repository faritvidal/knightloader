// Package pubgfile is Pubg-File on the XFileSharing client. It sends a
// visitor without a session from every file link to its sign-in page, so a
// link is checked and downloaded on the user's login only.
//
// The settings follow the PubgFileSi plugin of JDownloader (GPLv3).
package pubgfile

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is Pubg-File. A free download takes one connection, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:        "pubgfile",
	Name:      "Pubg-File",
	Host:      "pubg-file.si",
	OwnLogin:  true,
	FreeConns: 1,
}
