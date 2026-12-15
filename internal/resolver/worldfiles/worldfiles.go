// Package worldfiles is World-Files on the XFileSharing client. Its file
// page holds the free form straight away and writes the size in a panel
// beside the name. A download answers a single request, as JDownloader's
// plugin fetches it without resume.
//
// The patterns follow the WorldFilesCom plugin of JDownloader (GPLv3).
package worldfiles

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is World-Files.
var Site = &xfs.Site{
	ID:           "worldfiles",
	Name:         "World-Files",
	Host:         "world-files.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="statd">size</span>\s*<span><b>([\d.,]+)\s*([KMGT]?B)</b>`),
		}, xfs.Classic.Size),
	},
}
