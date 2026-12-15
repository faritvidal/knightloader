// Package cosmobox is Cosmobox on the XFileSharing client. Its file page
// writes the size in a chip under the name, and the second form counts down
// a minute and asks for a reCAPTCHA. Once the free downloads of an address
// are used up, the page says for how many hours. A free download answers a
// single request, as JDownloader's plugin fetches it without resume.
//
// The patterns follow the CosmoBoxOrg plugin of JDownloader (GPLv3).
package cosmobox

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Cosmobox. Its downloads take one connection.
var Site = &xfs.Site{
	ID:           "cosmobox",
	Name:         "Cosmobox",
	Host:         "cosmobox.org",
	OwnLogin:     true,
	FreeConns:    1,
	FreeOnce:     true,
	PremiumConns: 1,
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`rounded-md ">\s*([\d.,]+)\s*([KMGT]?B)\s*</div>`),
		}, xfs.Classic.Size),
		WaitText: regexp.MustCompile(`(?i)(?:You have to wait|You have reached your download limit \d+ files? for|You have downloaded \d+ files? per) ((?:\d+\s+[a-z]+,?\s*)+)`),
		Countdown: []*regexp.Regexp{
			regexp.MustCompile(`class="seconds[^"]*"[^>]*>\s*(\d+)\s*</span>`),
		},
	},
}
