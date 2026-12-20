// Package btafile is BtaFile on the XFileSharing client. Its file page sizes
// the file in brackets after the name in the heading, and the second form
// shows the script's own captcha of digits. A free download answers a single
// request, as JDownloader's plugin fetches it without resume.
//
// The connections follow the BtafileCom plugin of JDownloader (GPLv3).
package btafile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is BtaFile.
var Site = &xfs.Site{
	ID:           "btafile",
	Name:         "BtaFile",
	Host:         "btafile.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`\(([\d.,]+)\s*([KMGT]?B)\)\s*</h2>`),
		}, xfs.Classic.Size),
	},
}
