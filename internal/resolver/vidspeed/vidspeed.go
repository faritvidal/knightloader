// Package vidspeed is VidSpeed on the XFileSharing client, a video hoster
// whose file page plays an HLS stream from a packed script, which yt-dlp
// fetches.
package vidspeed

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is VidSpeed.
var Site = &xfs.Site{
	ID:        "vidspeed",
	Name:      "VidSpeed",
	Host:      "vidspeed.space",
	NoCaptcha: true,
	Media:     xfs.Video,
}
