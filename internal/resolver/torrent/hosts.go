package torrent

import (
	"net"
	"net/url"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/bencode"
)

// Hosts are the hosts the torrent behind uri has the client connect to before
// it knows a swarm: its trackers, web seeds, peers and DHT nodes.
func Hosts(uri string) ([]string, error) {
	var addresses []string
	if IsMagnet(uri) {
		m, err := parseMagnet(uri)
		if err != nil {
			return nil, err
		}
		addresses = slices.Concat(m.trackers, m.peers)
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
		for _, key := range []string{"announce", "announce-list", "url-list", "httpseeds", "nodes"} {
			addresses = append(addresses, texts(file[key])...)
		}
	}
	var hosts []string
	for _, a := range addresses {
		if h := hostOf(a); h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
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

// hostOf is the host of an address, or of a host with or without a port.
func hostOf(s string) string {
	if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		return h
	}
	return s
}
