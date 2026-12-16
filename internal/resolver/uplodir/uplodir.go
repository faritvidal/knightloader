// Package uplodir is Uplod.ir on the XFileSharing client, an Iranian hoster
// whose pages the English cookie turns into the script's words. Its file
// page holds the second form straight away with a short countdown, and
// writes the size in a box of its own.
//
// The connections follow the UplodIr plugin of JDownloader (GPLv3).
package uplodir

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Uplod.ir. Its downloads take one connection.
var Site = &xfs.Site{
	ID:           "uplodir",
	Name:         "Uplod.ir",
	Host:         "uplod.ir",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="statd">size</span>\s*<span>([\d.,]+)\s*([KMGT]?B)</span>`),
		}, xfs.Classic.Size),
	},
}
