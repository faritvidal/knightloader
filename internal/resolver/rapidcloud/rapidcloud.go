// Package rapidcloud is RapidCloud on the XFileSharing client. Its file page
// holds the second form straight away, counting down a minute and asking for
// an hCaptcha, and names the file in a heading of its own with the size in a
// badge. Some files are sold one by one and stay with a premium login.
//
// The patterns follow the RapidcloudCc plugin of JDownloader (GPLv3).
package rapidcloud

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is RapidCloud. It serves every download over one connection, and a
// free one without resume.
var Site = &xfs.Site{
	ID:           "rapidcloud",
	Name:         "RapidCloud",
	Host:         "rapidcloud.cc",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="download-title[^"]*">\s*([^<]+?)\s*</h1>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="dl-size-badge">([\d.,]+)\s*([KMGT]?B)<`),
		}, xfs.Classic.Size),
		PremiumOnly: regexp.MustCompile(`>\s*You're attempting to download a file that is available for direct purchases only|` + xfs.Classic.PremiumOnly.String()),
	},
}
