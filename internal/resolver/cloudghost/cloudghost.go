// Package cloudghost is CloudGhost on the XFileSharing client. A file link
// sends the visitor on to the site's download page with the file's code in a
// cookie, which the client's session carries. The file page names the file
// without a size, the second form sizes it and asks for nothing, and a file
// over the free size cap is turned away with its name and size.
//
// The connections follow the CloudghostNet plugin of JDownloader (GPLv3).
package cloudghost

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is CloudGhost. A download takes as many connections as asked for.
var Site = &xfs.Site{
	ID:       "cloudghost",
	Name:     "CloudGhost",
	Host:     "cloudghost.net",
	OwnLogin: true,
	Patterns: xfs.Patterns{
		Name: slices.Concat(xfs.Classic.Name, []*regexp.Regexp{
			regexp.MustCompile(`File:\s*<font[^>]*>\s*([^<]+?)\s*</font>`),
		}),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<b>size</b>:\s*([\d.,]+)\s*([KMGT]?B)\s*<`),
			regexp.MustCompile(`\[\s*<font[^>]*>\s*([\d.,]+)\s*([KMGT]?B)\s*</font>\s*\]`),
		}, xfs.Classic.Size),
	},
}
