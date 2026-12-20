// Package filestoreme is FileStore.me on the XFileSharing client, which is
// not filestore.to. Its file page offers only the free button and writes
// the size in a part of the page it comments out.
//
// The patterns follow the FilestoreMe plugin of JDownloader (GPLv3).
package filestoreme

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is FileStore.me. It serves every download over one connection.
var Site = &xfs.Site{
	ID:           "filestoreme",
	Name:         "FileStore.me",
	Host:         "filestore.me",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<span>Size ([\d.,]+)\s*([KMGT]?B)</span>`),
		}, xfs.Classic.Size),
	},
}
