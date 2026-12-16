// Package upbolt is Upbolt on the XFileSharing client, a video hoster whose
// player page loads the player only once the visitor presses play. The
// player then plays an HLS stream, which yt-dlp fetches.
package upbolt

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is Upbolt.
var Site = &xfs.Site{
	ID:        "upbolt",
	Name:      "Upbolt",
	Host:      "upbolt.to",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/e/%s",
}
