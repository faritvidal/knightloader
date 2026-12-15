// Package rapidrar is RapidRAR on the XFileSharing client. Its file page
// writes the size after the link in a span of its own.
//
// JDownloader ships its plugin for RapidRAR encrypted, so the patterns
// follow RapidRAR's own pages.
package rapidrar

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is RapidRAR.
var Site = &xfs.Site{
	ID:           "rapidrar",
	Name:         "RapidRAR",
	Host:         "rapidrar.com",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`</span>\s*\(([\d.,]+)\s*([KMGT]?B)\)\s*</font>`),
		}, xfs.Classic.Size),
	},
}
