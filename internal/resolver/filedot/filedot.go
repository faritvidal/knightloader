// Package filedot is Filedot on the XFileSharing client. It moved from
// filedot.to to filedot.sc and sends every first visit round a sign-on of
// its own, whose cookies the client keeps across the redirects. Its file
// page writes no size.
//
// The domains follow the FiledotXyz plugin of JDownloader (GPLv3) and the
// domains that redirect to filedot.sc today.
package filedot

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is Filedot. A premium download takes as many connections as asked
// for.
var Site = &xfs.Site{
	ID:        "filedot",
	Name:      "Filedot",
	Host:      "filedot.sc",
	OwnLogin:  true,
	FreeConns: 1,
}
