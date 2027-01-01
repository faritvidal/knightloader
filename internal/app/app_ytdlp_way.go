package app

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/mattn/go-ieproxy"
	"golang.org/x/net/http/httpproxy"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/netproxy"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
	"github.com/junkerderprovinz/knightloader/internal/socks5"
	"github.com/junkerderprovinz/knightloader/internal/vpnconn"
)

// ytdlpWay is the way one run of yt-dlp takes that may go as far inside the
// network as limit: through the VPN, through the system's proxy, or straight
// out. A run keeps to it to its end, as a live recording survives no change.
func (a *App) ytdlpWay(limit httpx.Scope, sockets bool) (ytdlp.Way, error) {
	way := netproxy.Way{Limit: limit, Dial: a.dialYtdlpVPN}
	if !a.through(vpnconn.Ytdlp) {
		proxy := systemProxy()
		way.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			return httpx.DialVia(ctx, proxy, network, address)
		}
		way.Plain = httpx.NewTransport(httpx.Options{Proxy: proxy, ResponseHeaderTimeout: 2 * time.Minute})
	}
	pass := a.ytdlpProxy.Grant(way)
	run := ytdlp.Way{Proxy: pass.URL(), Close: pass.Revoke}
	if !sockets {
		return run, nil
	}
	s, err := socks5.Start(ytdlpTunnel{way}, log.Printf)
	if err != nil {
		pass.Revoke()
		return ytdlp.Way{}, err
	}
	user, password := s.Credentials()
	run.Sockets = &url.URL{Scheme: "socks5h", User: url.UserPassword(user, password), Host: s.Addr()}
	run.Close = func() {
		pass.Revoke()
		_ = s.Close()
	}
	return run, nil
}

// dialYtdlpVPN connects through the VPN, which resolves a name at its far end,
// away from the home network. An address on the home network has no way through
// a tunnel.
func (a *App) dialYtdlpVPN(ctx context.Context, network, address string) (net.Conn, error) {
	if ap, err := netip.ParseAddrPort(address); err == nil && httpx.ScopeOf(ap.Addr()) != httpx.ScopePublic {
		return httpx.DialContext(ctx, network, address)
	}
	return ytdlpVPNDial(a)(ctx, network, address)
}

// ytdlpVPNDial is the VPN's dial, which the tests replace with one that
// records.
var ytdlpVPNDial = func(a *App) netproxy.DialFunc { return a.VPN.DialContext }

// ytdlpTunnel carries the WebSockets of one run of yt-dlp.
type ytdlpTunnel struct{ way netproxy.Way }

func (t ytdlpTunnel) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return t.way.Dial(httpx.Confine(ctx, t.way.Limit), network, address)
}

func (ytdlpTunnel) ListenPacket(context.Context, string) (net.PacketConn, error) {
	return nil, errors.ErrUnsupported
}

func (ytdlpTunnel) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return nil, errors.ErrUnsupported
}

// systemProxyMu keeps two readings of the system's proxy apart, which ieproxy
// stores in one place.
var systemProxyMu sync.Mutex

// systemProxy is the proxy yt-dlp finds for itself: the environment's, or else
// the one set up in Windows or macOS. As there, https goes through the proxy
// for http where it has none of its own.
func systemProxy() func(*http.Request) (*url.URL, error) {
	c := httpproxy.FromEnvironment()
	all := cmp.Or(os.Getenv("all_proxy"), os.Getenv("ALL_PROXY"))
	systemProxyMu.Lock()
	s := ieproxy.ReloadConf().Static
	systemProxyMu.Unlock()
	if s.Active && c.HTTPProxy == "" && c.HTTPSProxy == "" && all == "" {
		c = &httpproxy.Config{HTTPProxy: s.Protocols["http"], HTTPSProxy: s.Protocols["https"], NoProxy: s.NoProxy}
		all = s.Protocols[""]
		if socks := s.Protocols["socks"]; all == "" && socks != "" {
			all = "socks5://" + socks
		}
	}
	c.HTTPProxy = cmp.Or(c.HTTPProxy, all)
	c.HTTPSProxy = cmp.Or(c.HTTPSProxy, all, c.HTTPProxy)
	next := c.ProxyFunc()
	return func(r *http.Request) (*url.URL, error) { return next(r.URL) }
}

// ytdlpReach holds a run for task id to the reach its link was added with.
func (a *App) ytdlpReach(ctx context.Context, id string) context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	if t := a.tasks[id]; t != nil {
		if within := reachLimit(t); within != nil {
			return httpx.Confine(ctx, *within)
		}
	}
	return ctx
}

// heldToInternet reports whether a task for rawurl came from a website or
// another source that may not lead into the home network.
func (a *App) heldToInternet(rawurl string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, t := range a.tasks {
		if t.URL == rawurl && t.Reach == reachOf(&publicOnly) {
			return true
		}
	}
	return false
}
