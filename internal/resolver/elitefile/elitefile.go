// Package elitefile is EliteFile on the XFileSharing client. A file link
// hands the file's code to the site's download page in a cookie, and the
// files seen there are kept for premium accounts. Its usual sign-in page sets
// a cookie by script first, so the client signs in on the form at ?op=login.
//
// The patterns follow the ElitefileNet plugin of JDownloader (GPLv3).
package elitefile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is EliteFile. Its downloads answer a single request, over one
// connection.
var Site = &xfs.Site{
	ID:           "elitefile",
	Name:         "EliteFile",
	Host:         "elitefile.net",
	LoginPath:    "/?op=login",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat(xfs.Classic.Name, []*regexp.Regexp{
			regexp.MustCompile(`<h2>File:\s*<font[^>]*>([^<]+)</font>`),
		}),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`</font>\s*\[<font[^>]*>([\d.,]+)\s*([KMGT]?B)</font>\]`),
		}, xfs.Classic.Size),
	},
}
