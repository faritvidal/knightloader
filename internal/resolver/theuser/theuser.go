// Package theuser is Theuser.cloud on the XFileSharing client. Its file
// page holds the second form straight away with the script's own digit
// captcha, which the client reads off the page, and names and sizes the
// file only in the code for forums.
//
// The patterns follow the TheuserCloud plugin of JDownloader (GPLv3).
package theuser

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Theuser.cloud. A free download takes one connection, a premium
// one as many as asked for.
var Site = &xfs.Site{
	ID:        "theuser",
	Name:      "Theuser.cloud",
	Host:      "theuser.cloud",
	OwnLogin:  true,
	FreeConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{xfs.ForumName}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{xfs.ForumSize}, xfs.Classic.Size),
	},
}
