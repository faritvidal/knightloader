// Package savefiles is SaveFiles on the XFileSharing client, a video hoster
// whose player page loads the player only once the visitor presses play. The
// player then plays an HLS stream, which yt-dlp fetches.
package savefiles

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is SaveFiles.
var Site = &xfs.Site{
	ID:        "savefiles",
	Name:      "SaveFiles",
	Host:      "savefiles.com",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/e/%s",
}
