// Package fastbit is FastBit on the XFileSharing client. It keeps its files
// for premium accounts, and the page that turns a free visitor away still
// names and sizes the file above the player, so a link is checked for anyone
// and downloaded on the user's login. Its sign-in asks for a reCAPTCHA.
//
// The patterns follow the FastbitCc plugin of JDownloader (GPLv3).
package fastbit

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is FastBit. A free download answers a single request, a premium one
// takes two connections.
var Site = &xfs.Site{
	ID:           "fastbit",
	Name:         "FastBit",
	Host:         "fastbit.cc",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 2,
	Patterns: xfs.Patterns{
		Name: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="fhd-file-name">([^<]+)<`),
		}, xfs.Classic.Name),
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="fhd-file-size-value">([\d.,]+)\s*([KMGT]?B)<`),
		}, xfs.Classic.Size),
		PremiumOnly: regexp.MustCompile(`>\s*This file is restricted and can only be downloaded by Premium users|` + xfs.Classic.PremiumOnly.String()),
	},
}
