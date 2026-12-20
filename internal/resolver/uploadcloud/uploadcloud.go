// Package uploadcloud is UploadCloud on the XFileSharing client. The site
// answers on www.uploadcloud.pro. The file page writes the size in bold after
// "Size:", and the second form counts down behind a hidden span and asks for
// an hCaptcha.
//
// The patterns follow the UploadCloudPro plugin of JDownloader (GPLv3).
package uploadcloud

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is UploadCloud. It serves every download over one connection, and a
// free one without resume.
var Site = &xfs.Site{
	ID:           "uploadcloud",
	Name:         "UploadCloud",
	Host:         "uploadcloud.pro",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`Size:\s*<b>\s*([\d.,]+)\s*([KMGT]?B)\s*</b>`),
		}, xfs.Classic.Size),
		PremiumOnly: regexp.MustCompile(`>\s*This file is available for premium users only|` + xfs.Classic.PremiumOnly.String()),
	},
}
