// Package subyshare is SubyShare on the XFileSharing client. Its pages
// name and size the file in a heading, show the time a download would take
// in the same markup as a countdown, and ask for a picture captcha of six
// characters on the second form. A file over the free size limit is turned
// away on the second form with a message of its own.
//
// The patterns follow the SubyShareCom plugin of JDownloader (GPLv3).
package subyshare

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is SubyShare. It serves every download over one connection.
var Site = &xfs.Site{
	ID:           "subyshare",
	Name:         "SubyShare",
	Host:         "subyshare.com",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat(xfs.Classic.Name, []*regexp.Regexp{
			regexp.MustCompile(`</i>\s*([^<]+?)\s*<span class="label label-warning">`),
			regexp.MustCompile(`File:\s*<font[^>]*>\s*([^<]+?)\s*</font>`),
		}),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="label label-warning">\s*([\d.,]+)\s*([KMGT]?B)\s*<`),
			regexp.MustCompile(`\[\s*<font[^>]*>\s*([\d.,]+)\s*([KMGT]?B)\s*</font>\s*\]`),
		}, xfs.Classic.Size),
		PremiumOnly: regexp.MustCompile(xfs.Classic.PremiumOnly.String() + `|>\s*Please Upgrade to premium account to download this file`),
		// Only the second form's own countdown: the circles beside both forms
		// hold the time the download would take.
		Countdown: []*regexp.Regexp{
			regexp.MustCompile(`id="countdown">[^<]*<span class="seconds[^"]*">\s*(\d+)\s*<`),
		},
	},
}
