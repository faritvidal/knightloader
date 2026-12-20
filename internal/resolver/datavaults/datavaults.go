// Package datavaults is DataVaults on the XFileSharing client. Its file page
// writes the size under a label of its own, and the free download takes the
// script's two forms with a countdown and a reCAPTCHA on the second.
//
// The patterns are read off the site's own pages.
package datavaults

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is DataVaults. It serves every download over one connection.
var Site = &xfs.Site{
	ID:           "datavaults",
	Name:         "DataVaults",
	Host:         "datavaults.co",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`Size:</span>\s*([\d.,]+)\s*([KMGT]?B)`),
		}, xfs.Classic.Size),
	},
}
