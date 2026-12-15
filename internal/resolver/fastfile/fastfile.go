// Package fastfile is FastFile on the XFileSharing client. Its file page
// names the file and writes the size in a strip of its own, and the free
// form may answer that the file is for premium users only, in words of the
// site's own.
//
// The patterns follow the FastfileCc plugin of JDownloader (GPLv3).
package fastfile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is FastFile. A free download answers a single request, and every
// download goes over one connection.
var Site = &xfs.Site{
	ID:           "fastfile",
	Name:         "FastFile",
	Host:         "fastfile.cc",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat(xfs.Classic.Name, []*regexp.Regexp{
			regexp.MustCompile(`class="download-info-filename">\s*([^<]+?)\s*</p>`),
		}),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`download-info-file-label">Size</span>\s*<span class="download-info-file-value">\s*([\d.,]+)\s*([KMGT]?B)\s*<`),
		}, xfs.Classic.Size),
		PremiumOnly: regexp.MustCompile(`>\s*This file is available for Premium users only|` + xfs.Classic.PremiumOnly.String()),
	},
}
