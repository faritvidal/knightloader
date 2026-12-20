// Package daofile is Daofile on the XFileSharing client. The site sits
// behind Cloudflare's browser check, keeps most files for premium logins,
// and its file page names the file in a plain heading with the size after a
// disk icon.
package daofile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Daofile.
var Site = &xfs.Site{
	ID:           "daofile",
	Name:         "Daofile",
	Host:         "daofile.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Browser:      true,
	Patterns: xfs.Patterns{
		Name: slices.Concat(xfs.Classic.Name, []*regexp.Regexp{
			regexp.MustCompile(`class="download-file-summary"[\s\S]*?<h1>\s*([^<>]+?)\s*</h1>`),
		}),
		Size: []*regexp.Regexp{regexp.MustCompile(`glyphicon-hdd"></span>\s*([\d.,]+)\s*([KMGT]?B)\s*<`)},
	},
}
