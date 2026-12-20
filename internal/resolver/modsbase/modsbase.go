// Package modsbase is ModsBase on the XFileSharing client. Its file page
// holds the free form with its countdown straight away, and the page that
// answers it links to the file on an object store rather than on a download
// server of the script's.
//
// The patterns follow the ModsbaseCom plugin of JDownloader (GPLv3).
package modsbase

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is ModsBase. Its downloads answer a single request, over one
// connection.
var Site = &xfs.Site{
	ID:           "modsbase",
	Name:         "ModsBase",
	Host:         "modsbase.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="dl-strip-name">([^<]+)<`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="dl-btn-size">size:\s*([\d.,]+)\s*([KMGT]?B)<`),
		}, xfs.Classic.Size),
		Link: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="dl2-btn" href="(https://[^"]+)"`),
		}, xfs.Classic.Link),
	},
}
