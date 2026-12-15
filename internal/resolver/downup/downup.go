// Package downup is DownUp on the XFileSharing client. Its file page sizes
// the file in brackets after the link it repeats and holds the free and the
// premium button in forms of their own. The second form counts down and asks
// for a Turnstile captcha.
//
// The connections follow the DownupSpace plugin of JDownloader (GPLv3).
package downup

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is DownUp. A download takes as many connections as asked for.
var Site = &xfs.Site{
	ID:       "downup",
	Name:     "DownUp",
	Host:     "downup.me",
	OwnLogin: true,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`</span>\s*\(\s*([\d.,]+)\s*([KMGT]?B)\s*\)`),
		}, xfs.Classic.Size),
	},
}
