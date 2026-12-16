// Package mp4plus is MP4Plus on the XFileSharing client, a video hoster
// whose player page plays an MP4 file from a packed script.
package mp4plus

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is MP4Plus.
var Site = &xfs.Site{
	ID:        "mp4plus",
	Name:      "MP4Plus",
	Host:      "mp4plus.org",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/embed-%s.html",
}
