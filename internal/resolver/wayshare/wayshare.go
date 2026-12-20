// Package wayshare is WayShare on the XFileSharing client. The site sits
// behind Cloudflare's browser check and hosts mostly videos, most of them
// for premium logins only. Its pages name the file in the title of their
// heading and play a preview from the path the script's download links use,
// so the download link is the one on the download button.
package wayshare

import (
	"regexp"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is WayShare.
var Site = &xfs.Site{
	ID:           "wayshare",
	Name:         "WayShare",
	Host:         "wayshare.cc",
	OwnLogin:     true,
	FreeConns:    1,
	PremiumConns: 1,
	Browser:      true,
	Patterns: xfs.Patterns{
		Name:        []*regexp.Regexp{regexp.MustCompile(`class="download-title[^"]*"\s+title="([^"]+)"`)},
		Size:        []*regexp.Regexp{regexp.MustCompile(`>\s*Size:\s*([\d.,]+)\s*([KMGT]?B)\s*<`)},
		PremiumOnly: regexp.MustCompile(`>\s*This file is available for Premium users only\s*<`),
		Link:        []*regexp.Regexp{regexp.MustCompile(`<a[^>]*href="(https?://[^"]+)"[^>]*>\s*<i[^>]*data-feather="download"`)},
	},
}
