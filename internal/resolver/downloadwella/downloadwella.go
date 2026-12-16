// Package downloadwella is DownloadWella on the XFileSharing client. Its
// file page holds the second form straight away, without a countdown or a
// captcha, and writes the size in a panel beside the name.
//
// The connections follow the DownloadwellaCom plugin of JDownloader (GPLv3).
package downloadwella

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is DownloadWella. A download takes as many connections as asked for.
var Site = &xfs.Site{
	ID:       "downloadwella",
	Name:     "DownloadWella",
	Host:     "downloadwella.com",
	OwnLogin: true,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="statd">size</span>\s*<span>([\d.,]+)\s*([KMGT]?B)</span>`),
		}, xfs.Classic.Size),
	},
}
