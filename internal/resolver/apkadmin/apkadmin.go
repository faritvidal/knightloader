// Package apkadmin is APKadmin on the XFileSharing client, a hoster of
// Android apps. Its file page holds the second form with a short countdown
// straight away and gives the size in bytes in the code for forums. A
// download answers a single request, as JDownloader's plugin fetches it
// without resume.
//
// The patterns follow the ApkadminCom plugin of JDownloader (GPLv3).
package apkadmin

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is APKadmin. Its downloads take one connection.
var Site = &xfs.Site{
	ID:           "apkadmin",
	Name:         "APKadmin",
	Host:         "apkadmin.com",
	LoginPath:    "/?op=login",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<h2 class="file-name[^"]*">([^<]+)</h2>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{xfs.ForumSize}, xfs.Classic.Size),
	},
}
