// Package filoz is Filoz on the XFileSharing client. It sends a visitor
// without a session from every file link to its sign-in page, so a link is
// checked and downloaded on the user's login only.
//
// The patterns follow the FilozNet plugin of JDownloader (GPLv3).
package filoz

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Filoz. A free download takes one connection, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:        "filoz",
	Name:      "Filoz",
	Host:      "filoz.net",
	OwnLogin:  true,
	FreeConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`Filename:?\s*</label>\s*<input[^>]*readonly value="([^"]+)`),
		}, xfs.Classic.Name),
	},
}
