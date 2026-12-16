// Package doodstream is DoodStream on the XFileSharing client, a video
// hoster whose player asks the site for the address of the MP4 file with a
// token from the page.
//
// The domains follow the DoodstreamCom plugin of JDownloader (GPLv3).
package doodstream

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is DoodStream.
var Site = &xfs.Site{
	ID:        "doodstream",
	Name:      "DoodStream",
	Host:      "doodstream.com",
	NoCaptcha: true,
	Media:     xfs.Video,
	Player:    "/e/%s",
	Play:      play,
}

var (
	passPath = regexp.MustCompile(`\$\.get\('(/pass_md5/[^']+)'`)
	token    = regexp.MustCompile(`\?token=([A-Za-z0-9]+)&expiry=`)
)

// now is the clock the address's expiry is read from. Tests stop it.
var now = time.Now

// play asks the site for the file's address the way the player does. The
// player pads the address with ten random characters before the token,
// which the server does not check, so the token's own are used.
func play(ctx context.Context, body, _ string, fetch xfs.Fetch) (xfs.Stream, error) {
	pass, tok := passPath.FindStringSubmatch(body), token.FindStringSubmatch(body)
	if pass == nil || tok == nil || len(tok[1]) < 10 {
		return xfs.Stream{}, xfs.ErrNoPlayer
	}
	base, err := fetch(ctx, pass[1])
	if err != nil {
		return xfs.Stream{}, err
	}
	base = strings.TrimSpace(base)
	if !strings.HasPrefix(base, "https://") {
		return xfs.Stream{}, fmt.Errorf("the site answered the player with %q", base)
	}
	return xfs.Stream{URL: fmt.Sprintf("%s%s?token=%s&expiry=%d", base, tok[1][:10], tok[1], now().UnixMilli())}, nil
}
