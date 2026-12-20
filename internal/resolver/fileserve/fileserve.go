// Package fileserve is FileServe on the XFileSharing client. The file page
// writes the size before the upload date, and the second form counts down
// and asks for an hCaptcha.
//
// The patterns follow the FileserveCom plugin of JDownloader (GPLv3).
package fileserve

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is FileServe. A download uses as many connections as asked for.
var Site = &xfs.Site{
	ID:       "fileserve",
	Name:     "FileServe",
	Host:     "fileserve.com",
	OwnLogin: true,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`>\s*([\d.,]+)\s*([KMGT]?B)\s*</span>\s*\|\s*Uploaded on`),
		}, xfs.Classic.Size),
	},
}
