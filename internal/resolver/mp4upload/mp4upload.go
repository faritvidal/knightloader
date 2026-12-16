// Package mp4upload is mp4upload on the XFileSharing client, a video hoster.
// Its file page counts down before the download, while its player page plays
// the same file straight away, so the video is taken from there. The video
// server wants the player page as referer.
//
// The patterns follow the Mp4UploadCom plugin of JDownloader (GPLv3).
package mp4upload

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is mp4upload. It serves a video over two connections.
var Site = &xfs.Site{
	ID:        "mp4upload",
	Name:      "mp4upload",
	Host:      "mp4upload.com",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/embed-%s.html",
	FreeConns: 2,
}
