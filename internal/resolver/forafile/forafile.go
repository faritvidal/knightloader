// Package forafile is Forafile on the XFileSharing client. Its file page
// holds the second form straight away and names the file only in the
// heading.
package forafile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Forafile.
var Site = &xfs.Site{
	ID:       "forafile",
	Name:     "Forafile",
	Host:     "forafile.com",
	OwnLogin: true,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="download-title[^"]*">\s*([^<]+?)\s*</h1>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`Filesize:\s*<strong>\s*([\d.,]+)\s*([KMGT]?B)\s*</strong>`),
		}, xfs.Classic.Size),
	},
}
