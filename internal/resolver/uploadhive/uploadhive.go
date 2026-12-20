// Package uploadhive is UploadHive on the XFileSharing client. Its file
// page holds the second form straight away, without a captcha or a
// countdown, and gives the size in bytes in the code for forums.
//
// The patterns follow the UploadhiveCom plugin of JDownloader (GPLv3).
package uploadhive

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is UploadHive. A free download takes one connection, a premium one
// as many as asked for.
var Site = &xfs.Site{
	ID:        "uploadhive",
	Name:      "UploadHive",
	Host:      "uploadhive.com",
	OwnLogin:  true,
	FreeConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{xfs.ForumSize}, xfs.Classic.Size),
	},
}
