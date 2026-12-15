// Package fileaxa is FileAxa on the XFileSharing client. A file link sends
// the visitor on to the site's download page with the file's code in a
// cookie, which the client's session carries. The page names the file under
// a heading of its own and writes the size beside the link, and the free
// form takes files up to the site's free cap only.
//
// The patterns follow the FileaxaCom plugin of JDownloader (GPLv3).
package fileaxa

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is FileAxa. A free download takes two connections, a premium one as
// many as asked for.
var Site = &xfs.Site{
	ID:        "fileaxa",
	Name:      "FileAxa",
	Host:      "fileaxa.com",
	OwnLogin:  true,
	FreeConns: 2,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="dl0-size">([\d.,]+)\s*([KMGT]?B)<`),
		}, xfs.Classic.Size),
	},
}
