// Package sharemods is ShareMods on the XFileSharing client. Its file page
// holds the free form straight away and names and sizes the file in a box of
// its own. Its usual sign-in page sits behind Cloudflare's browser check, so
// the client signs in on the form the script serves at ?op=login, which is
// left open.
//
// The patterns follow the SharemodsCom plugin of JDownloader (GPLv3).
package sharemods

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is ShareMods. Its downloads answer a single request, over one
// connection.
var Site = &xfs.Site{
	ID:           "sharemods",
	Name:         "ShareMods",
	Host:         "sharemods.com",
	LoginPath:    "/?op=login",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="download__filename-content">\s*<strong>\s*([^<]+?)\s*</strong>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="download__filename-content">\s*<strong>[^<]*</strong>\s*<span>\(([\d.,]+)\s*([KMGT]?B)\)</span>`),
		}, xfs.Classic.Size),
	},
}
