// Package takefile is TakeFile on the XFileSharing client. It keeps most
// files for premium accounts, and the page that turns a free visitor away
// still names and sizes the file under a banner of its own. The sign-in form
// sits at ?op=login and asks for an hCaptcha, and a signed-in page signs out
// through /user_logout.
//
// The patterns follow the TakefileLink plugin of JDownloader (GPLv3).
package takefile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is TakeFile. It allows two connections for any download.
var Site = &xfs.Site{
	ID:           "takefile",
	Name:         "TakeFile",
	Host:         "takefile.link",
	LoginPath:    "/?op=login",
	OwnLogin:     true,
	FreeConns:    2,
	PremiumConns: 2,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`Download File</span>\s*<h1>([^<]+)</h1>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`Size <b>([\d.,]+)\s*([KMGT]?B)</b>`),
		}, xfs.Classic.Size),
		PremiumOnly: regexp.MustCompile(`>\s*This file is available for Premium users only|` + xfs.Classic.PremiumOnly.String()),
		SignedIn:    regexp.MustCompile(`href="[^"]*/user_logout"|` + xfs.Classic.SignedIn.String()),
	},
}
