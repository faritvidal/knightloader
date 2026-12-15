// Package up4ever is Up-4ever on the XFileSharing client. Its file page
// writes the size in a chip under the name, and the free form behind it
// counts down and asks for a Turnstile check. The page lengthens the wait for
// a browser that blocks its adverts, which the form's fields say is not
// running.
//
// The patterns follow the Up4everCom plugin of JDownloader (GPLv3).
package up4ever

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Up-4ever. It serves every download over one connection.
var Site = &xfs.Site{
	ID:           "up4ever",
	Name:         "Up-4ever",
	Host:         "up-4ever.net",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`ph-hard-drives"></i>\s*([\d.,]+)\s*([KMGT]?B)\s*<`),
		}, xfs.Classic.Size),
	},
}
