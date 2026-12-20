// Package dosya is Dosya.co on the XFileSharing client. Its file page is in
// Turkish whatever the language cookie says: it names the file in a heading
// of its own, writes the size under "Dosya Boyutu" and holds the second form
// with a countdown straight away. The page under /login.html sends a browser
// back to itself by a script, so the sign-in goes to the script's own page.
//
// The connections follow the DosyaCo plugin of JDownloader (GPLv3).
package dosya

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Dosya.co. A download uses as many connections as asked for.
var Site = &xfs.Site{
	ID:        "dosya",
	Name:      "Dosya.co",
	Host:      "dosya.co",
	LoginPath: "/?op=login",
	OwnLogin:  true,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`id="dlp-name">([^<]+)</h1>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<h6>Dosya Boyutu</h6>\s*<p>([\d.,]+)\s*([KMGT]?B)</p>`),
		}, xfs.Classic.Size),
		Countdown: []*regexp.Regexp{
			regexp.MustCompile(`id="countdown_str"[^>]*>(?:\s*<[^>]+>)*\s*Wait\s*(?:<[^>]+>\s*)*(\d+)\s*<`),
		},
	},
}
