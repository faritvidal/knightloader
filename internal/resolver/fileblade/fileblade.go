// Package fileblade is FileBlade on the XFileSharing client. The file page
// writes the size beside the name in its heading, and an owner can keep
// files over 1 MB from free downloads, which leaves them to a premium login.
//
// The connections follow the FilebladeCom plugin of JDownloader (GPLv3).
package fileblade

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is FileBlade. A download uses as many connections as asked for.
var Site = &xfs.Site{
	ID:       "fileblade",
	Name:     "FileBlade",
	Host:     "fileblade.com",
	OwnLogin: true,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<sup class="ml-2">([\d.,]+)\s*([KMGT]?B)</sup></h1>`),
		}, xfs.Classic.Size),
		PremiumOnly: regexp.MustCompile(`>\s*The file owner does not allow FREE users to download files which are over|` + xfs.Classic.PremiumOnly.String()),
	},
}
