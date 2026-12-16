// Package clicknplay is ClicknPlay on the XFileSharing client, a video
// hoster whose player page names an MP4 file. The player page leaves out the
// code, and a deleted video answers with a single line instead of a page.
package clicknplay

import (
	"regexp"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is ClicknPlay.
var Site = &xfs.Site{
	ID:          "clicknplay",
	Name:        "ClicknPlay",
	Host:        "clicknplay.to",
	NoCaptcha:   true,
	Media:       xfs.Video,
	Player:      "/embed-%s.html",
	CodeOffPage: true,
	Patterns:    xfs.Patterns{Gone: regexp.MustCompile(`^Can't create video code`)},
}
