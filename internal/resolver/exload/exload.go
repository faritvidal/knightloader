// Package exload is Ex-Load on the XFileSharing client. Its file page holds
// the free form with its countdown and hCaptcha straight away, names the
// file in a heading of its own and keeps some files for premium accounts.
//
// The patterns follow the ExLoadCom plugin of JDownloader (GPLv3).
package exload

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Ex-Load. It allows two connections for any download.
var Site = &xfs.Site{
	ID:           "exload",
	Name:         "Ex-Load",
	Host:         "ex-load.com",
	OwnLogin:     true,
	FreeConns:    2,
	PremiumConns: 2,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`<h1 class="fw-display[^"]*">([^<]+)</h1>`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="small-mono text-secondary">([\d.,]+)\s*([KMGT]?B)<`),
		}, xfs.Classic.Size),
		PremiumOnly: regexp.MustCompile(`This file is available for <span[^>]*>Premium Users only|` + xfs.Classic.PremiumOnly.String()),
	},
}
