package app

// Which links the backends that take nearly anything may claim. The direct
// download and the HTTP fallback fetch a URL as it stands, which on a file
// hoster saves the landing page and on a video site the player, reported as a
// finished download. yt-dlp tries its generic extractor on a hoster's page.
// Keeping them off those hosts is part of what they claim rather than of the
// priority order, so every row of the priority card can be moved and no order
// sends such a link down the wrong path.

import (
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/filehost"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
)

// hostClaims holds what rewireBackends learned about hosts. The resolvers ask
// it from Match, under the registry's lock and sometimes the app's, so it
// takes no lock but its own and the hoster list's.
type hostClaims struct {
	// hosters are the file hosters, the hosts the automatic order already
	// gives to a hoster backend before the direct download.
	hosters filehost.List

	mu sync.RWMutex
	// media are the video sites yt-dlp serves. They are left to it, so the set
	// is empty while yt-dlp is not running.
	media map[string]bool
}

func (c *hostClaims) setMedia(media map[string]bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.media = media
}

// setClients hands the hoster list the sites of every client of
// KnightLoader's own in rs.
func (c *hostClaims) setClients(rs []resolver.Resolver) {
	var domains []string
	for _, r := range rs {
		if hc, ok := r.(resolver.HosterClient); ok {
			domains = append(domains, hc.Domains()...)
		}
	}
	c.hosters.SetClients(domains)
}

// pageOnly reports whether a plain GET on host fetches a page instead of the
// file: a file hoster, or a video site while yt-dlp runs.
func (c *hostClaims) pageOnly(host string) bool {
	if c.hosters.Hoster(host) {
		return true
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return debrid.HostInSet(host, c.media)
}
