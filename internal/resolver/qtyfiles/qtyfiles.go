// Package qtyfiles is QtyFiles on the XFileSharing client. The file page
// names the file in a heading of its own and writes the size after "file
// size -", and the second form goes in without a countdown or a captcha.
//
// The connections follow the QtyFilesCom plugin of JDownloader (GPLv3).
package qtyfiles

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is QtyFiles. A free download takes one connection without resume, a
// premium one up to ten.
var Site = &xfs.Site{
	ID:           "qtyfiles",
	Name:         "QtyFiles",
	Host:         "qtyfiles.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 10,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`file size - ([\d.,]+)\s*([KMGT]?B)\b`),
		}, xfs.Classic.Size),
	},
}
