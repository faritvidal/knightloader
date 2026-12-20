// Package filedd is Filedd on the XFileSharing client. The site answers on
// plain HTTP under www only. Its file page holds the second form with the
// script's own digits straight away and writes the size in brackets after
// the name, and a file over the free size cap is kept for premium accounts.
// A free download answers a single request, as JDownloader's plugin fetches
// it without resume.
//
// The patterns follow the FileddCom plugin of JDownloader (GPLv3).
package filedd

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Filedd.
var Site = &xfs.Site{
	ID:           "filedd",
	Name:         "Filedd",
	Host:         "filedd.com",
	Origin:       "http://www.filedd.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="dfilename"><b>\s*([^<]+?)\s*\([\d.,]+\s*[KMGT]?B\)\s*</b>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`\(([\d.,]+)\s*([KMGT]?B)\)\s*</b></span>`),
		}, xfs.Classic.Size),
		PremiumOnly: regexp.MustCompile(`>\s*Free Members can download files no bigger than|` + xfs.Classic.PremiumOnly.String()),
	},
}
