// Package wetafiles is WetaFiles on the XFileSharing client. Its file page
// holds the second form straight away, without a captcha or a countdown, and
// shows no size. The name in its title is cut short with an ellipsis once it
// grows long, so only a name shown whole is read.
//
// The connections follow the WetafilesCom plugin of JDownloader (GPLv3).
package wetafiles

import (
	"regexp"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is WetaFiles. A free download takes one connection, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:        "wetafiles",
	Name:      "WetaFiles",
	Host:      "wetafiles.com",
	OwnLogin:  true,
	FreeConns: 1,
	Patterns: xfs.Patterns{
		Name: []*regexp.Regexp{
			regexp.MustCompile(`class="download-title[^"]*">\s*([^<>]*[^<>;\s])\s*</h1>`),
		},
	},
}
