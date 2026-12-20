// Package tstorage is TStorage on the XFileSharing client. A file link sends
// the visitor on to the site's download page with the file's code in a
// cookie, which the client's session carries. That page holds the second
// form with a short countdown straight away and cuts a long name short, so
// the name and the size in bytes are read from the code for forums beside
// it.
//
// The connections follow the TstorageInfo plugin of JDownloader (GPLv3).
package tstorage

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is TStorage. A free download takes one connection, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:        "tstorage",
	Name:      "TStorage",
	Host:      "tstorage.info",
	OwnLogin:  true,
	FreeConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`\[URL=[^\]]+\]([^\[]+?) - +\d+\[/URL\]`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`\[URL=[^\]]+\][^\[]+? - +(\d+)()\[/URL\]`),
		}, xfs.Classic.Size),
	},
}
