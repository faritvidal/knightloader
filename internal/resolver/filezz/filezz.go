// Package filezz is Filezz on the XFileSharing client. Its files go to
// premium accounts or to logins that pay the file's price, so a link is
// downloaded on the user's login only.
//
// The patterns follow the FilezzCloud plugin of JDownloader (GPLv3).
package filezz

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Filezz. A premium download takes as many connections as asked for.
var Site = &xfs.Site{
	ID:        "filezz",
	Name:      "Filezz",
	Host:      "filezz.cloud",
	OwnLogin:  true,
	FreeConns: 1,
	Patterns: xfs.Patterns{
		// The heading names the file and, on some pages, its size in
		// parentheses.
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="fas fa-file me-2"[^>]*></i>([^<]+?)(?:\s+\([\d.,]+ ?[KMGT]?B\))?</a>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="statd">size : ([\d.,]+) ?([KMGT]?B)<`),
			regexp.MustCompile(`class="fas fa-file me-2"[^>]*></i>[^<]+?\s+\(([\d.,]+) ?([KMGT]?B)\)</a>`),
		}, xfs.Classic.Size),
		Gone:        regexp.MustCompile(`(?i)<title>\s*404 Not Found|>\s*Error 404\s*<|>\s*File Not Found\s*<`),
		PremiumOnly: regexp.MustCompile(xfs.Classic.PremiumOnly.String() + `|>\s*Only premium members can download this file|You don't have sufficient funds in your account to cover this file price`),
	},
}
