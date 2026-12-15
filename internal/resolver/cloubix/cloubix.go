// Package cloubix is Cloubix on the XFileSharing client. Its file page
// names and sizes the file in a card of its own, and the second form counts
// down and asks for a Turnstile captcha.
//
// The patterns follow the CloubixCom plugin of JDownloader (GPLv3).
package cloubix

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Cloubix. A free download takes one connection, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:        "cloubix",
	Name:      "Cloubix",
	Host:      "cloubix.com",
	OwnLogin:  true,
	FreeConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<div class="cx-dl0-fname">([^<]+)</div>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<div class="cx-dl0-fsize">([\d.,]+)\s*([KMGT]?B)</div>`),
		}, xfs.Classic.Size),
	},
}
