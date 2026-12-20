// Package novafile is Novafile on the XFileSharing client. Its file page holds
// the second form straight away, with an hCaptcha drawn in reCAPTCHA's class
// whose answer the page's script posts to /ddl before the countdown starts.
// It writes sizes in units such as "Kb".
//
// The page patterns follow JDownloader's NovaFileCom plugin (GPLv3). The
// login stays with JDownloader, whose plugin signs in through Novafile's API.
package novafile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Novafile. A free download uses one connection.
var Site = &xfs.Site{
	ID:          "novafile",
	Name:        "Novafile",
	Host:        "novafile.org",
	FreeConns:   1,
	CaptchaPost: "/ddl",
	Patterns: xfs.Patterns{
		Name: []*regexp.Regexp{regexp.MustCompile(`id="file-info">\s*<div class="name">([^<>"]+)<`)},
		Size: []*regexp.Regexp{regexp.MustCompile(`(?i)<div class="size">\s*([\d.,]+)\s*([KMGT]?B)\s*<`)},
		Countdown: []*regexp.Regexp{
			regexp.MustCompile(`id="count"[^>]*>\s*(\d+)\s*<`),
		},
		Link: slices.Concat(xfs.Classic.Link, []*regexp.Regexp{
			regexp.MustCompile(`"(https?://s\d+\.[\w.-]+/[a-z0-9]{50,100}/[^"]+)"`),
			regexp.MustCompile(`href="(https?://[^<>"]+)"\s*class="btn btn[^"]*"`),
		}),
	},
}
