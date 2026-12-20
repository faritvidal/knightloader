// Package usersdrive is UsersDrive on the XFileSharing client. Its file page
// holds the free form with its countdown and Turnstile check straight away
// and names the file in a heading of its own.
//
// The patterns follow the UsersdriveCom plugin of JDownloader (GPLv3).
package usersdrive

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is UsersDrive. It allows two connections for any download.
var Site = &xfs.Site{
	ID:           "usersdrive",
	Name:         "UsersDrive",
	Host:         "usersdrive.com",
	OwnLogin:     true,
	FreeConns:    2,
	PremiumConns: 2,
	Adjust:       adjust,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="name">\s*<h4>([^<]+)</h4>`),
		}, xfs.Classic.Name),
	},
}

// adjust says no ad blocker is running, which JDownloader's plugin reports
// may keep a free download from being slowed down.
func adjust(f *xfs.Form, _ string) {
	if f.Op == "download2" && f.Fields.Has("adblock_detected") {
		f.Fields.Set("adblock_detected", "0")
	}
}
