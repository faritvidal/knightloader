// Package isracloud is Isra.cloud on the XFileSharing client. It keeps its
// files for premium accounts, which it calls Isra Pass, and the page that
// turns a free visitor away still names and sizes the file in a card of its
// own. Its sign-in asks for the script's own digit captcha, which the client
// reads off the page.
//
// The patterns follow the IsraCloud plugin of JDownloader (GPLv3).
package isracloud

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Isra.cloud.
var Site = &xfs.Site{
	ID:           "isracloud",
	Name:         "Isra.cloud",
	Host:         "isra.cloud",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 2,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="ipo-name"><span>([^<]+)</span>`),
			regexp.MustCompile(`class="desc"[^>]*>\s*<span>([^<>"]+)<`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="ipo-sz">\s*size:\s*([\d.,]+)\s*([KMGT]?B)\s*<`),
		}, xfs.Classic.Size),
		PremiumOnly: regexp.MustCompile(`>\s*This file is for <span[^>]*>Isra Pass</span> members|This file is available.{1,8}for Premium Users only|` + xfs.Classic.PremiumOnly.String()),
	},
}
