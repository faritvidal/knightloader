// Package hot4share is Hot4Share on the XFileSharing client. Its file page
// names the file without a size, and the page after the free form names and
// sizes it or turns a free visitor away from a file kept for premium
// accounts. A free download answers a single request, as JDownloader's
// plugin fetches it without resume.
//
// The connections follow the Hot4shareCom plugin of JDownloader (GPLv3).
package hot4share

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Hot4Share.
var Site = &xfs.Site{
	ID:           "hot4share",
	Name:         "Hot4Share",
	Host:         "hot4share.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat(xfs.Classic.Name, []*regexp.Regexp{
			regexp.MustCompile(`File:\s*<font[^>]*>\s*([^<]+?)\s*</font>`),
		}),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`\[\s*<font[^>]*>\s*([\d.,]+)\s*([KMGT]?B)\s*</font>\s*\]`),
		}, xfs.Classic.Size),
	},
}
