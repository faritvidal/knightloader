// Package asfile is ASFile.AL on the XFileSharing client. A file link sends
// the visitor on to the site's download page with the file's code in a
// cookie, which the client's session carries. That page holds the free form
// with its countdown and reCAPTCHA straight away and writes the size in a
// panel beside the name.
//
// The connections follow the AsfileAl plugin of JDownloader (GPLv3).
package asfile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is ASFile.AL. A free download uses one connection, a premium one up
// to ten.
var Site = &xfs.Site{
	ID:           "asfile",
	Name:         "ASFile.AL",
	Host:         "asfile.al",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 10,
	Patterns: xfs.Patterns{
		Name: slices.Concat(xfs.Classic.Name, []*regexp.Regexp{
			regexp.MustCompile(`<h2>File:\s*<font[^>]*>([^<]+)</font>`),
		}),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="statd">size</span>\s*<span>([\d.,]+)\s*([KMGT]?B)</span>`),
			regexp.MustCompile(`</font>\s*\[<font[^>]*>([\d.,]+)\s*([KMGT]?B)</font>\]`),
		}, xfs.Classic.Size),
	},
}
