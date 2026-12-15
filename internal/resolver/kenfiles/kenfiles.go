// Package kenfiles is KenFiles on the XFileSharing client. Its file page
// writes the size beside a hash and shows the waiting period before the free
// form is sent, a figure the second form counts down in a box of its own. A
// free download answers a single request, as JDownloader's plugin fetches it
// without resume.
//
// The patterns follow the KenfilesCom plugin of JDownloader (GPLv3).
package kenfiles

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is KenFiles. A premium download may use two connections.
var Site = &xfs.Site{
	ID:           "kenfiles",
	Name:         "KenFiles",
	Host:         "kenfiles.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 2,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`(?i)size:\s*([\d.,]+)\s*([KMGT]?B)\s*-:-`),
		}, xfs.Classic.Size),
		// Only the second form's box: the same figure on the file page is
		// the wait still to come, not one to sit out before the first form.
		Countdown: []*regexp.Regexp{
			regexp.MustCompile(`id="countdowns">\s*Wait\s*<span class="seconds[^"]*">\s*(\d+)\s*<`),
		},
	},
}
