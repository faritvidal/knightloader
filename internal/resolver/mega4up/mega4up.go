// Package mega4up is Mega4up on the XFileSharing client. Its file page
// writes the size in the first chip under the name. A free download answers
// a single request, as JDownloader's plugin fetches it without resume.
//
// The connections follow the Mega4upCom plugin of JDownloader (GPLv3).
package mega4up

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Mega4up.
var Site = &xfs.Site{
	ID:           "mega4up",
	Name:         "Mega4up",
	Host:         "mega4upload.net",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="dl-meta__chip">\s*([\d.,]+)\s*([KMGT]?B)\s*<`),
		}, xfs.Classic.Size),
	},
}
