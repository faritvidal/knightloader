// Package terabytez is TeraBytez on the XFileSharing client. It sends a
// visitor without a session from every file link to its sign-in page, so a
// link is checked and downloaded on the user's login only.
//
// The patterns follow the TerabytezOrg plugin of JDownloader (GPLv3).
package terabytez

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is TeraBytez. It serves every download over one connection.
var Site = &xfs.Site{
	ID:           "terabytez",
	Name:         "TeraBytez",
	Host:         "terabytez.org",
	OwnLogin:     true,
	MembersOnly:  true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="name"[^>]*>\s*<h4>([^<]+)</h4>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<span>Size ([\d.,]+)\s*([KMGT]?B)</span>`),
		}, xfs.Classic.Size),
	},
}
