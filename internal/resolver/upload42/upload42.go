// Package upload42 is Upload42 on the XFileSharing client. Its file page
// holds the free form with its countdown straight away, names the file in a
// heading of its own and writes the size in a pill beside it. The form
// answers with a redirect to the download server.
//
// The connections follow the Upload42Com plugin of JDownloader (GPLv3).
package upload42

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Upload42. It serves every download over one connection.
var Site = &xfs.Site{
	ID:           "upload42",
	Name:         "Upload42",
	Host:         "upload42.com",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="file-meta">\s*<h1>([^<]+)</h1>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="file-pill">\s*Size\s+([\d.,]+)\s*([KMGT]?B)\s*<`),
		}, xfs.Classic.Size),
	},
}
