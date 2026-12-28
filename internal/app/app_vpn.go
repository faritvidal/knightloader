package app

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/engine"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/netproxy"
	"github.com/junkerderprovinz/knightloader/internal/proxycfg"
	"github.com/junkerderprovinz/knightloader/internal/qbittorrent/nox"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/remotefs"
	"github.com/junkerderprovinz/knightloader/internal/signinbrowser"
	"github.com/junkerderprovinz/knightloader/internal/socks5"
	"github.com/junkerderprovinz/knightloader/internal/throttle"
	"github.com/junkerderprovinz/knightloader/internal/torrents"
	"github.com/junkerderprovinz/knightloader/internal/usenet"
	"github.com/junkerderprovinz/knightloader/internal/usenet/local"
	"github.com/junkerderprovinz/knightloader/internal/vpnconn"
)

// vpnRouteID is the connection a download carried through the VPN records.
const vpnRouteID = "vpn"

// vpnClasses are the requests of the app's own that each VPN switch carries
// along with the downloads.
var vpnClasses = map[vpnconn.Traffic]httpx.Class{
	vpnconn.Torrents: httpx.ClassTorrents,
	vpnconn.Hosters:  httpx.ClassHosters,
	vpnconn.Debrid:   httpx.ClassDebrid,
	vpnconn.Ytdlp:    httpx.ClassYtdlp,
}

// openVPN sets up the VPN downloads can go through and takes up the provider
// that was in use. It needs the credential store, where the logins are
// sealed, and the engine, whose torrent config follows it.
func (a *App) openVPN() error {
	m, err := vpnconn.New(vpnconn.Options{
		Store:      a.Accounts,
		StatePath:  filepath.Join(a.DataDir, "vpn.json"),
		ManualPort: func() int { return a.Settings.Get().Torrent.Port },
		OnChange:   a.applyVPN,
		Logf:       log.Printf,
	})
	if err != nil {
		return err
	}
	// Downloads, yt-dlp and the app's own requests reach the tunnel through a
	// loopback proxy of its own, which meters them like the engine's.
	px, err := netproxy.StartVia(a.Throttle, m.DialContext)
	if err != nil {
		return err
	}
	a.VPN, a.vpnProxy = m, px
	if a.publicProxy, err = netproxy.StartVia(throttle.New(), a.dialPublic); err != nil {
		_ = px.Close()
		return err
	}
	// qBittorrent is another program and cannot reach a tunnel that lives in
	// this one, so it goes through a SOCKS5 proxy of its own into it.
	tp, err := socks5.Start(torrentTunnel(a), log.Printf)
	if err != nil {
		_ = px.Close()
		_ = a.publicProxy.Close()
		return err
	}
	a.torrentProxy = tp
	a.Engine.HoldTorrentsWhile(a.torrentsHeld)
	m.Resume()
	a.applyVPN()
	return nil
}

// closeVPN leaves the classes that went through the VPN pointed at its closed
// proxy, so a request a backend still makes on the way out fails rather than
// leaving over the machine's own connection. The next openVPN sets them again.
func (a *App) closeVPN() {
	if a.VPN != nil {
		a.VPN.Close()
	}
	if a.vpnProxy != nil {
		_ = a.vpnProxy.Close()
	}
	if a.publicProxy != nil {
		_ = a.publicProxy.Close()
	}
	if a.torrentProxy != nil {
		_ = a.torrentProxy.Close()
	}
}

// torrentTunnel is where the torrent proxy sends what qBittorrent asks for:
// the VPN's tunnel, which the tests replace with one that records.
var torrentTunnel = func(a *App) socks5.Tunnel { return a.VPN }

// torrentsHeld reports whether torrents go through the VPN while its tunnel
// is down, so none of them can reach anybody.
func (a *App) torrentsHeld() bool {
	return a.through(vpnconn.Torrents) && !a.VPN.Up()
}

// applyVPN moves every kind of traffic to where the VPN switches put it. The
// engine's transfers follow at their next progress report (see keepOnRoute).
// The tunnel's watcher and a changed switch both call it, and the one that
// comes last has to see the switches as they are.
func (a *App) applyVPN() {
	a.vpnApply.Lock()
	defer a.vpnApply.Unlock()
	if err := a.pushTorrentConfig(); err != nil {
		log.Printf("torrent network not applied: %v", err)
	}
	// What the torrent proxy carried into the tunnel ends with the switch.
	if on := a.through(vpnconn.Torrents); a.torrentsVPN.Swap(on) && !on {
		a.torrentProxy.Drop()
	}
	for tr, c := range vpnClasses {
		var proxy *url.URL
		if a.through(tr) {
			proxy = a.vpnProxy.URL()
		}
		httpx.SetClassProxy(c, proxy)
	}
	hosters, ytdlp := a.through(vpnconn.Hosters), a.through(vpnconn.Ytdlp)
	movedHosters, movedYtdlp := a.hostersVPN.Swap(hosters) != hosters, a.ytdlpVPN.Swap(ytdlp) != ytdlp
	// A transfer on FTP or SFTP keeps the connection it has, so it is dialled
	// again.
	if movedHosters {
		a.spawn(a.redialRemoteServers)
	}
	// yt-dlp is told its proxy when it starts.
	if movedYtdlp {
		a.spawn(a.restartYtdlp)
	}
	if movedHosters || movedYtdlp {
		a.redialWindows()
	}
	// The Usenet servers' connections were dialled the way Usenet went then.
	if on := a.through(vpnconn.Usenet); a.usenetVPN.Swap(on) != on {
		a.redialNNTP()
	}
}

// windowRoute is the route of a browser window whose requests fall under t,
// nil for the machine's own connection.
func (a *App) windowRoute(t vpnconn.Traffic) signinbrowser.Route {
	if !a.through(t) {
		return nil
	}
	return a.VPN
}

// redialWindow is replaced by tests, which run no browser.
var redialWindow = (*signinbrowser.Manager).Redial

// redialWindows has the browser windows open their connections again.
func (a *App) redialWindows() {
	if m := a.browserCheckWindow.Load(); m != nil {
		redialWindow(m)
	}
	signInBrowserMu.Lock()
	m := signInBrowserByApp[a]
	signInBrowserMu.Unlock()
	if m != nil {
		redialWindow(m)
	}
}

func (a *App) through(t vpnconn.Traffic) bool {
	return a.VPN != nil && a.vpnProxy != nil && a.torrentProxy != nil && a.VPN.Through(t)
}

// withVPN sends the torrent client through the VPN while torrents go through
// it: by the torrent proxy, with the client tied to loopback so nothing goes
// around the proxy. A tunnel that is down makes the proxy refuse, so torrents
// wait rather than go out over the machine's own connection. Peers cannot
// connect through a SOCKS5 proxy, so a port the provider forwards is no use
// to torrents.
func (a *App) withVPN(c engine.TorrentConfig) engine.TorrentConfig {
	if px := a.qbitProxy(); px != nil {
		c.Interface = ""
		c.Proxy = &torrents.Proxy{Host: px.Host, Port: px.Port, User: px.User, Pass: px.Pass}
	}
	return c
}

// qbitProxy is the torrent proxy while torrents go through the VPN, nil
// otherwise.
func (a *App) qbitProxy() *nox.Proxy {
	if !a.through(vpnconn.Torrents) {
		return nil
	}
	user, pass := a.torrentProxy.Credentials()
	return &nox.Proxy{Host: "127.0.0.1", Port: a.torrentProxy.Port(), User: user, Pass: pass}
}

// trafficOf is the VPN switch a task's download falls under, by the backend
// that fetches it.
func trafficOf(t *core.Task) vpnconn.Traffic {
	service, _, _ := strings.Cut(t.Resolver, resolver.AccountSep)
	switch service {
	case "torrent":
		return vpnconn.Torrents
	case "ytdlp":
		return vpnconn.Ytdlp
	case local.ResolverID:
		return vpnconn.Usenet
	case usenet.ResolverID:
		// Fetched from a debrid service, which ties its links to the address
		// that asked its API.
		return vpnconn.Debrid
	}
	if s, ok := accounts.Lookup(service); ok && s.Group == accounts.GroupDebrid {
		return vpnconn.Debrid
	}
	return vpnconn.Hosters
}

// vpnRoute is the route of an engine download that goes through the VPN: a
// hoster's or a debrid service's. Torrents are carried by the torrent client's
// own binding, and yt-dlp and the own Usenet servers by their own hooks.
func (a *App) vpnRoute(t *core.Task) (proxycfg.Route, bool) {
	switch tr := trafficOf(t); tr {
	case vpnconn.Hosters, vpnconn.Debrid:
		if a.through(tr) {
			u := a.vpnProxy.URL()
			pass, _ := u.User.Password()
			return proxycfg.Route{ID: vpnRouteID, Scheme: u.Scheme, Host: u.Host, Username: u.User.Username(), Password: pass}, true
		}
	}
	return proxycfg.Route{}, false
}

// misroutedLocked returns the route t's engine transfer belongs on when a VPN
// switch has changed since it started: into the tunnel once its switch is on,
// back to its own connection once the switch is off. A transfer whose own
// connection is busy or unusable stays in the tunnel until that changes.
// Caller holds a.mu.
func (a *App) misroutedLocked(t *core.Task) (proxycfg.Route, string, bool) {
	r, through := a.vpnRoute(t)
	if through == (t.Connection == vpnRouteID) {
		return proxycfg.Route{}, "", false
	}
	if through {
		return r, vpnRouteID, true
	}
	r, chosen, err := a.routeForLocked(t, hostOf(t.URL))
	if err != nil {
		return proxycfg.Route{}, "", false
	}
	return r, chosen, true
}

// keepOnRoute moves the engine transfer engineID onto the route its task's
// VPN switch asks for. The engine reports a running transfer twice a second,
// so after a switch none goes on where it went for longer than that. engineID
// is the task's own id, or that of the file of a torrent a debrid service
// fetched.
func (a *App) keepOnRoute(engineID string) {
	taskID := a.torrentFiles.taskOf(engineID)
	a.mu.Lock()
	t := a.tasks[taskID]
	if t == nil || !a.active[taskID] || a.rerouting[engineID] {
		a.mu.Unlock()
		return
	}
	r, chosen, misrouted := a.misroutedLocked(t)
	if misrouted {
		a.rerouting[engineID] = true
	}
	a.mu.Unlock()
	if misrouted {
		a.spawn(func() { a.reroute(taskID, engineID, r, chosen) })
	}
}

// reroute has the engine move the transfer engineID onto r, and records the
// connection on the task once it has. A transfer the engine cannot move yet is
// tried again at its next report or resume.
func (a *App) reroute(taskID, engineID string, r proxycfg.Route, chosen string) {
	moved := a.Engine.Reroute(engineID, r)
	a.mu.Lock()
	delete(a.rerouting, engineID)
	t := a.tasks[taskID]
	if !moved || t == nil {
		a.mu.Unlock()
		return
	}
	t.Connection = chosen
	c := a.copyLocked(t)
	a.mu.Unlock()
	a.publish(&c)
}

// ytdlpProxy is the proxy yt-dlp goes through, "" for the machine's own
// connection.
func (a *App) ytdlpProxy() string {
	if !a.through(vpnconn.Ytdlp) {
		return ""
	}
	return a.vpnProxy.URL().String()
}

// dialHoster connects to an FTP or SFTP server, through the VPN while hosters
// go through it. An address on the home network has no way through a tunnel.
func (a *App) dialHoster(ctx context.Context, network, address string) (net.Conn, error) {
	if ap, err := netip.ParseAddrPort(address); a.through(vpnconn.Hosters) && (err != nil || httpx.ScopeOf(ap.Addr()) == httpx.ScopePublic) {
		return a.VPN.DialContext(ctx, network, address)
	}
	return httpx.DialContext(ctx, network, address)
}

// redialRemoteServers has the running FTP and SFTP transfers carry on over a
// new connection.
func (a *App) redialRemoteServers() {
	a.bmu.RLock()
	b := a.remotefs
	a.bmu.RUnlock()
	if b != nil {
		a.restartRuns(b, remotefs.ResolverID, func(string) bool { return false })
	}
}

// restartYtdlp has the running yt-dlp downloads carry on over the connection
// yt-dlp goes through. A live recording stays where it is, since stopping it
// would end it.
func (a *App) restartYtdlp() {
	a.bmu.RLock()
	b := a.ytdlpRuns
	a.bmu.RUnlock()
	if b != nil {
		a.restartRuns(b, "ytdlp", b.Recording)
	}
}

// restartRuns stops every download b is fetching for the resolver, but for
// those stay names, and has it carry on with a new run.
func (a *App) restartRuns(b interface {
	Halt(taskID string) bool
	Resume(taskID string)
}, resolverID string, stay func(taskID string) bool) {
	a.mu.Lock()
	var running []string
	for id := range a.active {
		if t := a.tasks[id]; t != nil && t.Resolver == resolverID {
			running = append(running, id)
		}
	}
	a.mu.Unlock()
	for _, id := range running {
		if stay(id) || !b.Halt(id) {
			continue
		}
		a.mu.Lock()
		active := a.active[id]
		a.mu.Unlock()
		if active {
			b.Resume(id)
		}
	}
}

// dialPublic connects to an address on the internet, over the way yt-dlp takes.
func (a *App) dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	if !a.through(vpnconn.Ytdlp) {
		return httpx.DialContext(httpx.Confine(ctx, httpx.ScopePublic), network, address)
	}
	// A name is resolved at the far end of the tunnel, away from the home network.
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if ip, err := netip.ParseAddr(host); err == nil && httpx.ScopeOf(ip) != httpx.ScopePublic {
		return nil, fmt.Errorf("%w (%s)", httpx.ErrRefused, ip)
	}
	return a.VPN.DialContext(ctx, network, address)
}

// usenetDialer dials the own Usenet servers through the VPN while Usenet goes
// through it, decided on every connection.
type usenetDialer struct{ a *App }

func (d *usenetDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if d.a.through(vpnconn.Usenet) {
		return d.a.VPN.DialContext(ctx, network, address)
	}
	nd := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	return nd.DialContext(ctx, network, address)
}
