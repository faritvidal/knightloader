// Package fileq is FileQ on the XFileSharing client. Its file page holds the
// free form with its countdown and Turnstile check straight away and names
// and sizes the file in a card of its own.
//
// The patterns are read off the site's own pages.
package fileq

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is FileQ. It serves every download over one connection.
var Site = &xfs.Site{
	ID:           "fileq",
	Name:         "FileQ",
	Host:         "fileq.net",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="download-title[^"]*">\s*<div class="float-start">([^<]+)</div>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`(?s)class="download-meta[^"]*">.*?<span>([\d.,]+)\s*([KMGT]?B)</span>`),
		}, xfs.Classic.Size),
	},
}
