// Package ubiqfile is UbiqFile on the XFileSharing client. It keeps videos
// from free downloads behind a player of stills, whose page still names and
// sizes the file. Its /login sits behind Cloudflare's browser check, so the
// sign-in uses the script's own address of the form.
//
// The patterns follow the UbiqfileCom plugin of JDownloader (GPLv3).
package ubiqfile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is UbiqFile. It serves every download over one connection, a free
// one in a single request.
var Site = &xfs.Site{
	ID:           "ubiqfile",
	Name:         "UbiqFile",
	Host:         "ubiqfile.com",
	LoginPath:    "/?op=login",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`id="dfilename">([^<]+)<`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="file-meta-line">\s*Size:\s*([\d.,]+)\s*([KMGT]?B)`),
		}, xfs.Classic.Size),
	},
}
