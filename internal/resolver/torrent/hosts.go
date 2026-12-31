package torrent

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/bencode"
)

// errUnclearHost is an address the torrent client may read another host in
// than KnightLoader does.
var errUnclearHost = errors.New("the torrent has an address with no clear host")

// Hosts are the hosts the torrent behind uri has the client connect to before
// it knows a swarm: its trackers, web seeds, peers and DHT nodes. It fails when
// one of them cannot be read or there are more than MaxTrackers.
func Hosts(uri string) ([]string, error) {
	var urls, peers []string
	if IsMagnet(uri) {
		m, err := parseMagnet(uri)
		if err != nil {
			return nil, err
		}
		urls = slices.Concat(m.trackers, m.seeds)
		for _, peer := range m.peers {
			host := peer
			if strings.Contains(peer, ":") {
				if host, _, err = net.SplitHostPort(peer); err != nil {
					return nil, errUnclearHost
				}
			}
			peers = append(peers, host)
		}
	} else {
		b, err := DecodeBytes(uri)
		if err != nil {
			return nil, err
		}
		v, err := bencode.Decode(b)
		if err != nil {
			return nil, err
		}
		file, _ := v.(map[string]any)
		for _, key := range []string{"announce", "announce-list", "url-list", "httpseeds"} {
			urls = append(urls, texts(file[key])...)
		}
		peers = texts(file["nodes"])
	}
	var found []string
	for _, u := range urls {
		host, err := hostOf(u)
		if err != nil {
			return nil, err
		}
		found = append(found, host)
	}

	var hosts []string
	seen := map[string]bool{"": true}
	for _, h := range append(found, peers...) {
		if seen[h] {
			continue
		}
		if !clearHost(h) {
			return nil, errUnclearHost
		}
		if len(hosts) == MaxTrackers {
			return nil, fmt.Errorf("the torrent names more than %d hosts", MaxTrackers)
		}
		seen[h] = true
		hosts = append(hosts, h)
	}
	return hosts, nil
}

// texts are the strings in v and in the lists it holds.
func texts(v any) []string {
	switch v := v.(type) {
	case []byte:
		return []string{string(v)}
	case []any:
		var out []string
		for _, x := range v {
			out = append(out, texts(x)...)
		}
		return out
	}
	return nil
}

// hostOf is the host in the address of a tracker or web seed, empty for a text
// that is no address. The torrent client also connects where url.Parse fails,
// as over a bad escape in the path, so the host is cut out as the client does.
func hostOf(address string) (string, error) {
	_, rest, ok := strings.Cut(strings.TrimSpace(address), "://")
	if !ok {
		return "", nil
	}
	rest, _, _ = strings.Cut(rest, "/")
	if login, host, ok := strings.Cut(rest, "@"); ok {
		// Without a password the client takes the login for part of the host.
		if !strings.Contains(login, ":") || strings.Contains(host, "@") {
			return "", errUnclearHost
		}
		rest = host
	}
	if inner, ok := strings.CutPrefix(rest, "["); ok {
		host, _, ok := strings.Cut(inner, "]")
		if !ok {
			return "", errUnclearHost
		}
		return host, nil
	}
	if i := strings.IndexAny(rest, ":?#"); i >= 0 {
		rest = rest[:i]
	}
	return rest, nil
}

// clearHost reports whether host is an address or a name everybody reads alike.
// The system's lookup, which the torrent client uses, also takes "127.1" and
// "0x7f000001" for addresses.
func clearHost(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	if strings.ContainsFunc(host, func(r rune) bool {
		return r < 0x80 && !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9') && !strings.ContainsRune("-._", r)
	}) {
		return false
	}
	name := strings.TrimSuffix(host, ".")
	_, err := strconv.ParseUint(name[strings.LastIndexByte(name, '.')+1:], 0, 64)
	return err != nil
}
