// Package florenfile is Florenfile on the XFileSharing client. The site sits
// behind Cloudflare's browser check, and its file page writes the size in a
// span of its own. The second form counts down ninety seconds and asks for
// an hCaptcha, and a free download takes one connection without resume.
package florenfile

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Florenfile.
var Site = &xfs.Site{
	ID:           "florenfile",
	Name:         "Florenfile",
	Host:         "florenfile.com",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 4,
	Browser:      true,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`class="d-block">\s*Size:\s*([\d.,]+)\s*([KMGT]?B)\s*<`),
		}, xfs.Classic.Size),
	},
}
