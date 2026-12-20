// Package dailyuploads is DailyUploads on the XFileSharing client. Its file
// page writes the size in a chip of its own, and it serves every download
// over one connection.
//
// The domains follow the DailyuploadsNet plugin of JDownloader (GPLv3) and
// the domains DailyUploads answers under today.
package dailyuploads

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is DailyUploads, under any of the domains it answers under.
var Site = &xfs.Site{
	ID:           "dailyuploads",
	Name:         "DailyUploads",
	Host:         "dailyuploads.net",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`size:\s*<b>([\d.,]+)\s*([KMGT]?B)</b>`),
		}, xfs.Classic.Size),
	},
}
