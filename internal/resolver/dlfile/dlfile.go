// Package dlfile is DL-file on the XFileSharing client, a hoster of game
// mods. Its file page holds the second form straight away, without a
// captcha or a countdown, and names the file in a box of its own.
//
// The patterns follow the DlFileCom plugin of JDownloader (GPLv3).
package dlfile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is DL-file. Its downloads take one connection.
var Site = &xfs.Site{
	ID:           "dlfile",
	Name:         "DL-file",
	Host:         "dl-file.com",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<div class="filename">([^<]+)</div>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`File Size:\s*([\d.,]+)\s*([KMGT]?B)`),
		}, xfs.Classic.Size),
	},
}
