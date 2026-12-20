// Package hexload is Hexload on the XFileSharing client. Its file page
// writes the size in a line of its own, its second form waits out a
// countdown of its own beside a shorter hidden one, and the last page hands
// the download link to its script in base64.
//
// The patterns follow the HexuploadNet plugin of JDownloader (GPLv3).
package hexload

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Hexload. It serves every download over one connection.
var Site = &xfs.Site{
	ID:           "hexload",
	Name:         "Hexload",
	Host:         "hexload.com",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`File Size:\s*([\d.,]+)\s*([KMGT]?B)\b`),
		}, xfs.Classic.Size),
		// A deleted file's page offers an advert as the file's replacement.
		Gone: regexp.MustCompile(`The original file is no longer available`),
		Countdown: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`id="timer_sec"[^>]*>\s*(\d+)\s*<`),
		}, xfs.Classic.Countdown),
		Link: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`(?:start_worker|ldl\.ld)\('(aHR0c[A-Za-z0-9+/=]+)'`),
		}, xfs.Classic.Link),
	},
}
