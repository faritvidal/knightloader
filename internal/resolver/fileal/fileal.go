// Package fileal is File.al on the XFileSharing client. Its file page may
// hold the free form with its countdown and reCAPTCHA straight away, writes
// the size in a panel beside the name, and its sign-in asks for a reCAPTCHA.
//
// The patterns follow the FileAl plugin of JDownloader (GPLv3).
package fileal

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is File.al. A free download answers a single request, a premium one
// takes as many connections as asked for.
var Site = &xfs.Site{
	ID:        "fileal",
	Name:      "File.al",
	Host:      "file.al",
	OwnLogin:  true,
	FreeConns: 1,
	FreeOnce:  true,
	Patterns: xfs.Patterns{
		Name: slices.Concat(xfs.Classic.Name, []*regexp.Regexp{
			regexp.MustCompile(`<h2>File:\s*<font[^>]*>([^<]+)</font>`),
		}),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="statd">size</span>\s*<span>([\d.,]+)\s*([KMGT]?B)</span>`),
			regexp.MustCompile(`</font>\s*\[<font[^>]*>([\d.,]+)\s*([KMGT]?B)</font>\]`),
		}, xfs.Classic.Size),
	},
}
