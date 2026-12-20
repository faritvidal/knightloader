// Package filextras is Filextras on the XFileSharing client. Its file page
// writes the size under the name, below an advert that names a daily limit
// of its own.
//
// JDownloader has no plugin of its own for Filextras, so the patterns follow
// Filextras' own pages.
package filextras

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Filextras.
var Site = &xfs.Site{
	ID:           "filextras",
	Name:         "Filextras",
	Host:         "filextras.com",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="name">\s*<h5>[^<]*</h5>\s*<span>([\d.,]+)\s*([KMGT]?B)</span>`),
		}, xfs.Classic.Size),
	},
}
