// Package hxfile is Hxfile on the XFileSharing client. Its file page holds
// the second form straight away, with the countdown and the reCAPTCHA, and
// writes the size in a box of its own. The sign-in page sits behind
// Cloudflare's browser check while the file pages do not, so a login stays
// with JDownloader and the client downloads for free.
//
// The connections follow the HxfileCo plugin of JDownloader (GPLv3).
package hxfile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Hxfile. A free download takes one connection.
var Site = &xfs.Site{
	ID:        "hxfile",
	Name:      "Hxfile",
	Host:      "hxfile.co",
	FreeConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="statd">size</span>\s*<span>([\d.,]+)\s*([KMGT]?B)</span>`),
		}, xfs.Classic.Size),
	},
}
