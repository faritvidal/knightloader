// Package hostname reads the name a browser reached the app under and tells
// the ones nobody outside the home network can own from the rest. A page that
// points its own name at this machine is the same site to the browser, so on
// an install that asks for no password the name is all that gives it away.
package hostname

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/idna"
)

// HomeSuffixes are domains under which an outsider can point no name at an
// address in the home network. The first seven are not in the public DNS:
// localhost, local, home.arpa and internal are reserved, home is held back
// for good, and lan and localdomain were never handed out. FRITZ! owns
// fritz.box, and Tailscale publishes no name under ts.net with an address of
// its user's choosing.
var HomeSuffixes = []string{
	".localhost", ".local", ".home.arpa", ".internal", ".home", ".lan", ".localdomain", ".fritz.box", ".ts.net",
}

// Of is the name or address in a Host header, in lower case and without its
// port, brackets or trailing dot, or false for a header no browser sends.
func Of(host string) (string, bool) {
	bracketed := strings.HasPrefix(host, "[")
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else if inner, ok := strings.CutSuffix(host, "]"); ok && bracketed {
		host = inner[1:]
	}
	if bracketed {
		a, err := netip.ParseAddr(host)
		return a.String(), err == nil && a.Is6()
	}
	name := strings.ToLower(strings.TrimSuffix(host, "."))
	return name, valid(name)
}

func valid(name string) bool {
	if len(name) > 253 {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if label == "" || len(label) > 63 || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return false
		}
	}
	return true
}

// AtHome reports whether an outsider cannot make name, as Of returns it, lead
// here: an IP address, a name without a dot, which only a registry could
// publish, or one under HomeSuffixes.
func AtHome(name string) bool {
	if _, err := netip.ParseAddr(name); err == nil {
		return true
	}
	return !strings.Contains(name, ".") || slices.ContainsFunc(HomeSuffixes, func(s string) bool { return strings.HasSuffix(name, s) })
}

// ErrNoName is why Clean refuses what somebody typed.
var ErrNoName = errors.New("not a host name")

// Clean is Of for a name somebody typed, who may have pasted a whole address
// or written the name in their own script.
func Clean(typed string) (string, error) {
	host := strings.TrimSpace(typed)
	if strings.Contains(host, "://") {
		u, err := url.Parse(host)
		if err != nil || u.User != nil {
			return "", fmt.Errorf("%w: %q", ErrNoName, typed)
		}
		host = u.Host
	}
	if ascii, err := typedNames.ToASCII(host); err == nil {
		host = ascii
	}
	name, ok := Of(host)
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrNoName, typed)
	}
	return name, nil
}

// typedNames spells a name as a browser does before it asks for it. An
// underscore is no host name by the book, and browsers go there all the same.
var typedNames = idna.New(idna.MapForLookup(), idna.BidiRule(), idna.StrictDomainName(false))
