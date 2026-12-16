// Package brupload is BRupload on the XFileSharing client. Its pages are the
// script's own in Portuguese, which the English cookie turns into the
// script's words where the patterns read them. The file page shows no size,
// and the second form turns a visitor away from files over 1 GB.
//
// The connections follow the BrUploadNet plugin of JDownloader (GPLv3).
package brupload

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is BRupload. A free download takes one connection, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:        "brupload",
	Name:      "BRupload",
	Host:      "brupload.net",
	OwnLogin:  true,
	FreeConns: 1,
}
