// Package rarefile is RareFile.net on the XFileSharing client. The site
// answers on plain HTTP only, under www. Its file page holds the second form
// straight away, with a countdown of a minute and a picture captcha. A file
// whose server broke down is gone for good: the page asks people to have it
// uploaded again. Every page hides a wait of an hour and the words for a
// missing file, which are dropped before the page is read.
//
// The page patterns follow JDownloader's RareFileNet plugin (GPLv3). The
// login stays with JDownloader.
package rarefile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is RareFile.net. A free download uses one connection.
var Site = &xfs.Site{
	ID:        "rarefile",
	Name:      "RareFile.net",
	Host:      "rarefile.net",
	Origin:    "http://www.rarefile.net",
	FreeConns: 1,
	Rewrite:   func(page string) string { return hidden.ReplaceAllString(page, "") },
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<td><font color="red">([^<>"]+)</font></td>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<td>Size : ([\d.,]+)\s*([KMGT]?B)&nbsp;`),
		}, xfs.Classic.Size),
		Gone: regexp.MustCompile(`(?i)<b>\s*File Not Found\s*</b>|>\s*No such file with this filename|>\s*This server has crashed`),
	},
}

var hidden = regexp.MustCompile(`(?is)<div style="[^"]*display:\s?none;?">.*?</div>`)
