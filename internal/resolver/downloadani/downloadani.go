// Package downloadani is DownloadAni.me on the XFileSharing client. A file
// link sends the visitor on to the site's download page with the file's code
// in a cookie, which the client's session carries. The pages are the
// script's own, and the second form counts down three minutes and asks for
// an hCaptcha. A free download answers a single request, as JDownloader's
// plugin fetches it without resume.
//
// The connections follow the DownloadAniMe plugin of JDownloader (GPLv3).
package downloadani

import "github.com/junkerderprovinz/knightloader/internal/resolver/xfs"

// Site is DownloadAni.me. A premium download takes as many connections as
// asked for.
var Site = &xfs.Site{
	ID:        "downloadani",
	Name:      "DownloadAni.me",
	Host:      "downloadani.me",
	OwnLogin:  true,
	FreeConns: 1,
	FreeOnce:  true,
}
