// Package uploadao is Uploadao on the XFileSharing client. Its file page
// names and sizes the file in a banner of its own and holds the free button
// only. The second form counts down a minute and asks for a Turnstile
// captcha.
//
// The connections follow the UploadaoCom plugin of JDownloader (GPLv3).
package uploadao

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Uploadao. A download takes as many connections as asked for.
var Site = &xfs.Site{
	ID:       "uploadao",
	Name:     "Uploadao",
	Host:     "uploadao.com",
	OwnLogin: true,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="dl0-file-size">\s*([\d.,]+)\s*([KMGT]?B)\s*<`),
		}, xfs.Classic.Size),
	},
}
