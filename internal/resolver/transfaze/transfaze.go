// Package transfaze is TransFaze on the XFileSharing client. The file page
// writes the size under the name's heading, and the second form counts down
// a minute against a token of the site's own, without a captcha.
//
// The connections follow the TransfazeCom plugin of JDownloader (GPLv3).
package transfaze

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is TransFaze. A free download takes one connection, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:        "transfaze",
	Name:      "TransFaze",
	Host:      "transfaze.com",
	OwnLogin:  true,
	FreeConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`dl-file-name">[^<]*</h1>\s*<div class="small text-muted">([\d.,]+)\s*([KMGT]?B)\s*<`),
		}, xfs.Classic.Size),
	},
}
