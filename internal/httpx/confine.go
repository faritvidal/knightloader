package httpx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"syscall"
)

// Scope is how far inside the network an address sits, from the open internet
// inwards.
type Scope int

const (
	ScopePublic Scope = iota
	// ScopeLocal is this machine and the LAN: loopback, the private ranges and
	// carrier-grade NAT.
	ScopeLocal
	// ScopeInternal is what no fetched page has any business reaching: link-local
	// addresses, where cloud metadata services answer, and multicast.
	ScopeInternal
)

// ErrRefused is a connection a confined request was not allowed to make.
var ErrRefused = errors.New("httpx: the address is further inside the network than the one that was entered")

var (
	carrierNAT = netip.MustParsePrefix("100.64.0.0/10")
	// nat64 and nat64Local carry an IPv4 address in their last four bytes,
	// sixToFour right after its prefix.
	nat64      = netip.MustParsePrefix("64:ff9b::/96")
	nat64Local = netip.MustParsePrefix("64:ff9b:1::/48")
	sixToFour  = netip.MustParsePrefix("2002::/16")
	// metadataAddrs are cloud metadata endpoints outside the link-local ranges.
	metadataAddrs = []netip.Addr{
		netip.MustParseAddr("fd00:ec2::254"),
		netip.MustParseAddr("100.100.100.200"),
	}
)

// interfaceAddrs is replaced by tests.
var interfaceAddrs = net.InterfaceAddrs

// ScopeOf places one address. An address it cannot read counts as internal. The
// zone only picks an interface, and no prefix contains an address that has one.
func ScopeOf(a netip.Addr) Scope {
	a = embeddedIPv4(a.Unmap().WithZone(""))
	switch {
	case !a.IsValid(), a.IsLinkLocalUnicast(), a.IsMulticast(), a.IsLinkLocalMulticast(),
		a.IsInterfaceLocalMulticast():
		return ScopeInternal
	}
	for _, m := range metadataAddrs {
		if a == m {
			return ScopeInternal
		}
	}
	// 0.0.0.0 connects to this machine on Linux.
	if a.IsLoopback() || a.IsPrivate() || a.IsUnspecified() || carrierNAT.Contains(a) || onOwnNetwork(a) {
		return ScopeLocal
	}
	return ScopePublic
}

// embeddedIPv4 is the IPv4 address a translator or tunnel sends a to, or a.
func embeddedIPv4(a netip.Addr) netip.Addr {
	b := a.As16()
	switch {
	case nat64.Contains(a), nat64Local.Contains(a):
		return netip.AddrFrom4([4]byte(b[12:]))
	case sixToFour.Contains(a):
		return netip.AddrFrom4([4]byte(b[2:6]))
	}
	return a
}

// onOwnNetwork reports whether a is an address of this machine or in the IPv6
// network of one of its interfaces, where every device has a global address.
func onOwnNetwork(a netip.Addr) bool {
	addrs, _ := interfaceAddrs()
	for _, i := range addrs {
		p, err := netip.ParsePrefix(i.String())
		if err == nil && (p.Addr().Unmap() == a || p.Bits() >= 64 && p.Contains(a)) {
			return true
		}
	}
	return false
}

// ScopeOfHost resolves host and returns the innermost scope among its
// addresses. A name that does not resolve here counts as public: the request
// would fail on it anyway, or it goes through a proxy that resolves it.
func ScopeOfHost(ctx context.Context, host string) Scope {
	if a, err := netip.ParseAddr(host); err == nil {
		return ScopeOf(a)
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return ScopePublic
	}
	s := ScopePublic
	for _, a := range addrs {
		s = max(s, ScopeOf(a))
	}
	return s
}

// ScopeOfHostFor is ScopeOfHost for a request of class c. While c has a class
// proxy, such as the one into the VPN tunnel, a name is resolved at the far
// end and nowhere else, so it counts as public instead of being looked up
// here, where the local resolver would see every host the tunnel hides.
func ScopeOfHostFor(ctx context.Context, c Class, host string) Scope {
	if tunnelled(c, host) {
		return ScopePublic
	}
	return ScopeOfHost(ctx, host)
}

// tunnelled reports whether class c has a proxy that resolves host.
func tunnelled(c Class, host string) bool {
	if _, err := netip.ParseAddr(host); err == nil || c == "" {
		return false
	}
	classMu.Lock()
	defer classMu.Unlock()
	return classProxies[c] != nil
}

// Resolves reports whether host has an address. A name that a proxy of class c
// resolves at the far end is taken to have one.
func Resolves(ctx context.Context, c Class, host string) bool {
	if tunnelled(c, host) {
		return true
	}
	_, err := net.DefaultResolver.LookupHost(ctx, host)
	return err == nil
}

// LimitOfHost is the scope to confine requests to that a page or feed on host
// chooses: the outermost among the host's addresses. Its owner writes the DNS
// records, so one private address among public ones must not open the LAN.
func LimitOfHost(ctx context.Context, host string) Scope {
	if a, err := netip.ParseAddr(host); err == nil {
		return ScopeOf(a)
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return ScopePublic
	}
	return outermost(addrs)
}

// LimitOfURL is LimitOfHost for the host of raw, ScopePublic where it names none.
func LimitOfURL(ctx context.Context, raw string) Scope {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return ScopePublic
	}
	return LimitOfHost(ctx, u.Hostname())
}

func outermost(addrs []netip.Addr) Scope {
	if len(addrs) == 0 {
		return ScopePublic
	}
	s := ScopeInternal
	for _, a := range addrs {
		s = min(s, ScopeOf(a))
	}
	return s
}

// LimitOfHostFor is LimitOfHost for requests of class c, with the names a
// class proxy resolves left alone as ScopeOfHostFor leaves them.
func LimitOfHostFor(ctx context.Context, c Class, host string) Scope {
	if tunnelled(c, host) {
		return ScopePublic
	}
	return LimitOfHost(ctx, host)
}

type confineKey struct{}

// Confine returns a context under which a client from this package connects to
// no address further inside the network than limit, and never widens a limit
// ctx already has. A caller following addresses a page chose passes the scope
// of the address the user entered, so a LAN page can be crawled on purpose but
// a public one cannot steer a request into the LAN.
//
// The check runs at dial time, after the name is resolved, so a DNS answer
// that changes after a check cannot get past it. A proxied request is checked
// by resolving its host when it is handed to the proxy.
func Confine(ctx context.Context, limit Scope) context.Context {
	if outer, ok := Confinement(ctx); ok && outer < limit {
		limit = outer
	}
	return context.WithValue(ctx, confineKey{}, limit)
}

// Confinement is the limit Confine put on ctx, false for none.
func Confinement(ctx context.Context) (Scope, bool) {
	limit, ok := ctx.Value(confineKey{}).(Scope)
	return limit, ok
}

// checkAddr enforces a confinement on one resolved address.
func checkAddr(ctx context.Context, address string) error {
	limit, ok := Confinement(ctx)
	if !ok {
		return nil
	}
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if ScopeOf(ap.Addr()) > limit {
		return fmt.Errorf("%w (%s)", ErrRefused, ap.Addr())
	}
	return nil
}

// DialContext connects to address under the confinement of ctx, for the
// protocols that are not HTTP.
func DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return Confined(net.Dialer{Timeout: DefaultDialTimeout, KeepAlive: keepAlive}).DialContext(ctx, network, address)
}

// Confined is d holding each connection to the confinement of its context.
func Confined(d net.Dialer) *net.Dialer {
	d.ControlContext = func(ctx context.Context, _, address string, _ syscall.RawConn) error {
		return checkAddr(ctx, address)
	}
	return &d
}

// scopedTransport keeps a pool of connections for each confinement. The check
// runs when a connection is dialled, so a confined request must not be given one
// that a freer request opened.
type scopedTransport struct {
	free     *http.Transport
	confined [ScopeInternal + 1]*http.Transport
}

func newScopedTransport(o Options) *scopedTransport {
	t := &scopedTransport{free: NewTransport(o)}
	for i := range t.confined {
		t.confined[i] = NewTransport(o)
	}
	return t
}

func (t *scopedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if limit, ok := Confinement(req.Context()); ok {
		return t.confined[limit].RoundTrip(req)
	}
	return t.free.RoundTrip(req)
}

func (t *scopedTransport) CloseIdleConnections() {
	t.free.CloseIdleConnections()
	for _, c := range t.confined {
		c.CloseIdleConnections()
	}
}

// proxies is what a transport has been told to proxy through. The connection
// to the proxy is the operator's choice, so it is not held to a request's
// confinement. class is the transport's class, whose proxy resolves names
// itself. internet holds every request to public addresses.
type proxies struct {
	addrs    sync.Map
	class    Class
	internet bool
}

// LocalServices lets tests put the servers of an Internet client on 127.0.0.1.
var LocalServices atomic.Bool

func (p *proxies) confine(ctx context.Context) context.Context {
	if p.internet && !LocalServices.Load() {
		return Confine(ctx, ScopePublic)
	}
	return ctx
}

func (p *proxies) proxy(next func(*http.Request) (*url.URL, error)) func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		u, err := next(req)
		if err != nil {
			return nil, err
		}
		if limit, ok := Confinement(p.confine(req.Context())); ok {
			unchecked := u != nil
			if u == nil {
				// dial lets the address of a proxy through, a direct request
				// to it included.
				_, unchecked = p.addrs.Load(proxyAddr(req.URL))
			}
			if unchecked && ScopeOfHostFor(req.Context(), p.class, req.URL.Hostname()) > limit {
				return nil, fmt.Errorf("%w (%s)", ErrRefused, req.URL.Hostname())
			}
		}
		if u != nil {
			p.addrs.Store(proxyAddr(u), true)
		}
		return u, nil
	}
}

// proxyAddr is the address the transport dials for a proxy.
func proxyAddr(u *url.URL) string {
	if port := u.Port(); port != "" {
		return net.JoinHostPort(u.Hostname(), port)
	}
	port := "80"
	switch u.Scheme {
	case "https":
		port = "443"
	case "socks5", "socks5h":
		port = "1080"
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// dial checks each address a confined request connects to, and lets a
// connection to a proxy through.
func (p *proxies) dial(d *net.Dialer) func(context.Context, string, string) (net.Conn, error) {
	checked := Confined(*d)
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if _, ok := p.addrs.Load(addr); ok {
			return d.DialContext(ctx, network, addr)
		}
		return checked.DialContext(p.confine(ctx), network, addr)
	}
}
