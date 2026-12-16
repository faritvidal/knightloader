// Package dupload is DUpload on the XFileSharing client. Its file page holds
// the second form straight away, without a countdown or a captcha, and
// writes the size in a panel beside the name.
//
// JDownloader has no plugin for DUpload, so the patterns follow its own
// pages. Its other domains are parked.
package dupload

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is DUpload. A free download uses one connection, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:        "dupload",
	Name:      "DUpload",
	Host:      "dupload.net",
	OwnLogin:  true,
	FreeConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="statd">size</span>\s*<span>([\d.,]+)\s*([KMGT]?B)</span>`),
		}, xfs.Classic.Size),
	},
}
