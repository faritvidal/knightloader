// Package upzur is UpZur on the XFileSharing client, a hoster of videos
// that plays them on the file page. That page holds the second form straight
// away, without a captcha or a countdown. Its title cuts a long name short,
// so the name is read from the HTML code offered for sharing, which carries
// it whole. The sign-in form is at /login.
//
// The connections follow the UpzurCom plugin of JDownloader (GPLv3).
package upzur

import (
	"regexp"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is UpZur. A free download takes one connection, a premium one as many
// as asked for.
var Site = &xfs.Site{
	ID:        "upzur",
	Name:      "UpZur",
	Host:      "upzur.com",
	LoginPath: "/login",
	OwnLogin:  true,
	FreeConns: 1,
	Patterns: xfs.Patterns{
		Name: []*regexp.Regexp{
			regexp.MustCompile(`href="https://upzur\.com/[A-Za-z0-9]{12}/[^"]*" target=_blank>([^<>]+?) - [\d.,]+ [KMGT]?B</a>`),
		},
		Size: []*regexp.Regexp{
			regexp.MustCompile(`Size: <strong>([\d.,]+)\s*([KMGT]?B)</strong>`),
		},
	},
}
