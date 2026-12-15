// Package rarlink is Rarlink on the XFileSharing client. Its file page
// writes the size after "File size:", and a free download answers a single
// request, as JDownloader's plugin fetches it without resume.
//
// The connections follow the RarlinkCom plugin of JDownloader (GPLv3).
package rarlink

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Rarlink.
var Site = &xfs.Site{
	ID:           "rarlink",
	Name:         "Rarlink",
	Host:         "rarlink.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`>\s*File size:\s*([\d.,]+)\s*([KMGT]?B)\s*<`),
		}, xfs.Classic.Size),
	},
}
