package app

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/netproxy"
	"github.com/junkerderprovinz/knightloader/internal/signinbrowser"
	"github.com/junkerderprovinz/knightloader/internal/sitelogin"
	"github.com/junkerderprovinz/knightloader/internal/usenet/local"
	"github.com/junkerderprovinz/knightloader/internal/vpn/vpntest"
	"github.com/junkerderprovinz/knightloader/internal/vpnconn"
)

func TestEachDownloadFallsUnderItsVPNSwitch(t *testing.T) {
	cases := map[string]vpnconn.Traffic{
		"torrent":         vpnconn.Torrents,
		"ytdlp":           vpnconn.Ytdlp,
		local.ResolverID:  vpnconn.Usenet,
		"usenet":          vpnconn.Debrid,
		"realdebrid":      vpnconn.Debrid,
		"torbox#work":     vpnconn.Debrid,
		"direct":          vpnconn.Hosters,
		"http":            vpnconn.Hosters,
		"rapidgator":      vpnconn.Hosters,
		"hostheaders-xyz": vpnconn.Hosters,
	}
	for resolverID, want := range cases {
		if got := trafficOf(&core.Task{Resolver: resolverID}); got != want {
			t.Errorf("%s falls under %s, want %s", resolverID, got, want)
		}
	}
}

// connectedVPN brings up a provider in a, against a server in the process.
func connectedVPN(t *testing.T, a *App) *vpntest.Server {
	t.Helper()
	srv := vpntest.Start(t)
	if _, err := a.VPN.Connect("custom", map[string]string{"config": srv.Config()}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for !customConnected(a) {
		if ctx.Err() != nil {
			t.Fatal("the VPN did not connect")
		}
		time.Sleep(50 * time.Millisecond)
	}
	return srv
}

func customConnected(a *App) bool {
	for _, p := range a.VPN.State().Providers {
		if p.ID == "custom" {
			return p.State == "connected"
		}
	}
	return false
}

func TestTheVPNSwitchesSendEachKindOfDownloadThroughTheTunnel(t *testing.T) {
	a := newAccountsTestApp(t)
	connectedVPN(t, a)
	hoster := &core.Task{Resolver: "direct"}
	if _, ok := a.vpnRoute(hoster); ok {
		t.Error("a hoster download goes through the VPN with its switch off")
	}

	a.VPN.SetRoutes(vpnconn.Routes{Torrents: true, Hosters: true, Ytdlp: true, Debrid: true, Usenet: true})
	r, ok := a.vpnRoute(hoster)
	if !ok || r.Host != a.vpnProxy.Addr() {
		t.Fatalf("hoster route %+v, want the VPN's proxy", r)
	}
	if _, ok := a.vpnRoute(&core.Task{Resolver: "torrent"}); ok {
		t.Error("a torrent was given a proxy route; the torrent client binds to the tunnel itself")
	}

	// Through the proxy a request reaches the server's own port 80, which no
	// other way leads to.
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(a.vpnProxy.URL())}, Timeout: 10 * time.Second}
	resp, err := client.Get("http://" + vpntest.ServerAddr.String() + "/")
	if err != nil {
		t.Fatalf("through the VPN's proxy: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != vpntest.ExitAddr {
		t.Errorf("the proxy answered %q", b)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := a.usenetDial.DialContext(ctx, "tcp", vpntest.ServerAddr.String()+":7")
	if err != nil {
		t.Fatalf("a Usenet connection does not go through the tunnel: %v", err)
	}
	c.Close()
}

func TestADownloadThroughADownVPNWaits(t *testing.T) {
	a := newAccountsTestApp(t)
	srv := connectedVPN(t, a)
	a.VPN.SetRoutes(vpnconn.Routes{Usenet: true})
	srv.Close()
	a.VPN.Disconnect()
	a.VPN.Connect("custom", map[string]string{"config": srv.Config()})

	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := a.usenetDial.DialContext(ctx, "tcp", "127.0.0.1:1")
	if err == nil || time.Since(start) < 600*time.Millisecond {
		t.Errorf("a dial with the tunnel down ended after %s with %v; want it held until the caller gives up", time.Since(start), err)
	}
}

func TestTorrentsStayOnTheProxyAndWaitWhileTheTunnelIsDown(t *testing.T) {
	a := newAccountsTestApp(t)
	srv := connectedVPN(t, a)
	a.VPN.SetRoutes(vpnconn.Routes{Torrents: true})
	if ov := a.TorrentOverview(); !ov.VPN || ov.VPNDown || a.torrentsHeld() {
		t.Fatalf("with the tunnel up: %+v, held %v", ov, a.torrentsHeld())
	}
	srv.Close()
	a.VPN.Disconnect()
	a.VPN.Connect("custom", map[string]string{"config": srv.Config()})
	if ov := a.TorrentOverview(); !ov.VPN || !ov.VPNDown || !a.torrentsHeld() {
		t.Errorf("with the tunnel down: %+v, held %v", ov, a.torrentsHeld())
	}
	px := a.Engine.TorrentPrefs().Proxy
	if px == nil || px.Port != a.torrentProxy.Port() {
		t.Errorf("torrents left the proxy while the tunnel was down: %+v", px)
	}
}

// Hoster requests that went through the VPN do not fall back to the machine's
// own connection once the app closes: a backend can still be on its way out.
func TestAfterCloseHosterRequestsStayOffTheDirectConnection(t *testing.T) {
	t.Cleanup(func() { httpx.SetClassProxy(httpx.ClassHosters, nil) })
	a := newAccountsTestApp(t)
	connectedVPN(t, a)
	a.VPN.SetRoutes(vpnconn.Routes{Hosters: true})
	reached := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		reached <- struct{}{}
	}))
	defer srv.Close()

	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	c := httpx.New(httpx.Options{Class: httpx.ClassHosters, Timeout: 2 * time.Second})
	if resp, err := c.Get(srv.URL); err == nil {
		resp.Body.Close()
	}
	select {
	case <-reached:
		t.Error("a hoster request went out directly after the app closed")
	default:
	}
}

func TestIconsAndTheHosterCheckTakeTheRouteOfTheHosters(t *testing.T) {
	var asked []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.String())
		http.NotFound(w, r)
	}))
	t.Cleanup(proxy.Close)
	at, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	httpx.SetClassProxy(httpx.ClassHosters, at)
	t.Cleanup(func() { httpx.SetClassProxy(httpx.ClassHosters, nil) })

	for _, c := range []*http.Client{iconClient, reachClient} {
		if resp, err := browserGet(t.Context(), c, "http://hoster.example/", "*/*"); err == nil {
			resp.Body.Close()
		}
	}
	if !slices.Equal(asked, []string{"http://hoster.example/", "http://hoster.example/"}) {
		t.Errorf("the hosters' proxy was asked for %q, want both requests", asked)
	}
}

func TestOfflineHostersAreNotAskedWhileTheirTunnelIsDown(t *testing.T) {
	t.Cleanup(func() { httpx.SetClassProxy(httpx.ClassHosters, nil) })
	a := newAccountsTestApp(t)
	var asked atomic.Int32
	prev := hostOfflineReason
	hostOfflineReason = func(context.Context, string) string { asked.Add(1); return OfflineNoDNS }
	t.Cleanup(func() { hostOfflineReason = prev })
	srv := connectedVPN(t, a)
	a.VPN.SetRoutes(vpnconn.Routes{Hosters: true})
	srv.Close()
	a.VPN.Disconnect()
	if _, err := a.VPN.Connect("custom", map[string]string{"config": srv.Config()}); err != nil {
		t.Fatal(err)
	}
	a.recheckOfflineHosters(t.Context())
	if n := asked.Load(); n != 0 {
		t.Errorf("%d hosters were asked outside the VPN", n)
	}
}

func TestARunningYtdlpDownloadFollowsItsVPNSwitch(t *testing.T) {
	a := newAccountsTestApp(t)
	connectedVPN(t, a)
	runs := filepath.Join(t.TempDir(), "runs")
	t.Setenv(ytdlpRunsEnv, runs)
	yb := a.ytdlpBackend(os.Args[0])
	t.Cleanup(yb.HaltAll)
	a.mu.Lock()
	a.tasks["v"] = &core.Task{ID: "v", URL: "https://video.example/watch/1", Resolver: "ytdlp", Status: core.StatusRunning}
	a.active["v"] = true
	a.mu.Unlock()
	run := func(n int) string {
		t.Helper()
		for range 400 {
			b, _ := os.ReadFile(runs)
			if lines := strings.Split(string(b), "\n"); len(lines) > n {
				return lines[n-1]
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("yt-dlp was not started %d times", n)
		return ""
	}

	yb.Download("v", "https://video.example/watch/1", nil, 0)
	tunnelled := make(chan string, 1)
	was := ytdlpVPNDial
	t.Cleanup(func() { ytdlpVPNDial = was })
	ytdlpVPNDial = func(*App) netproxy.DialFunc {
		return func(_ context.Context, _, address string) (net.Conn, error) {
			tunnelled <- address
			return nil, errors.New("the tunnel ends here")
		}
	}
	ask := func(line, address string) {
		t.Helper()
		_, conf, _ := strings.Cut(line, " stdin: ")
		raw, err := strconv.Unquote(strings.TrimPrefix(conf, "--proxy "))
		if err != nil {
			t.Fatalf("yt-dlp was told %q", conf)
		}
		proxy, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}, Timeout: 10 * time.Second}
		resp, err := c.Get("http://" + address)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadGateway {
			t.Errorf("yt-dlp's proxy answered %s for %s", resp.Status, address)
		}
	}
	// The link is on the internet, so its run is refused this machine.
	ask(run(1), "127.0.0.1:1")
	if len(tunnelled) != 0 {
		t.Errorf("yt-dlp went through the VPN with its switch off, to %s", <-tunnelled)
	}
	a.VPN.SetRoutes(vpnconn.Routes{Ytdlp: true})
	ask(run(2), "video.example:80")
	if len(tunnelled) != 1 || <-tunnelled != "video.example:80" {
		t.Error("yt-dlp did not go on through the VPN")
	}
}

func TestTheBrowserWindowsAreDialledAgainWhenAVPNSwitchMovesThem(t *testing.T) {
	a := newAccountsTestApp(t)
	connectedVPN(t, a)
	check := signinbrowser.NewManager(t.Context(), signinbrowser.Config{})
	a.browserCheckWindow.Store(check)
	both := []*signinbrowser.Manager{check, a.SignInBrowser()}
	var redialled []*signinbrowser.Manager
	was := redialWindow
	t.Cleanup(func() { redialWindow = was })
	redialWindow = func(m *signinbrowser.Manager) { redialled = append(redialled, m) }
	for _, c := range []struct {
		routes vpnconn.Routes
		want   []*signinbrowser.Manager
	}{
		{vpnconn.Routes{Ytdlp: true}, both},
		{vpnconn.Routes{Ytdlp: true, Hosters: true}, both},
		{vpnconn.Routes{Ytdlp: true, Hosters: true, Debrid: true}, nil},
		{vpnconn.Routes{}, both},
	} {
		redialled = nil
		a.VPN.SetRoutes(c.routes)
		if !slices.Equal(redialled, c.want) {
			t.Errorf("a switch to %+v dialled %d windows again, want %d", c.routes, len(redialled), len(c.want))
		}
	}
}

func TestTheBrowserWindowsFollowTheVPNSwitches(t *testing.T) {
	a := newAccountsTestApp(t)
	connectedVPN(t, a)
	patreon, _ := sitelogin.Lookup("patreon")
	for _, c := range []struct {
		routes   vpnconn.Routes
		site     sitelogin.Site
		throughs bool
	}{
		{vpnconn.Routes{}, patreon, false},
		{vpnconn.Routes{Hosters: true}, patreon, false},
		{vpnconn.Routes{Ytdlp: true}, patreon, true},
		{vpnconn.Routes{Ytdlp: true}, sitelogin.Site{ID: protectorSite}, false},
		{vpnconn.Routes{Hosters: true}, sitelogin.Site{ID: protectorSite}, true},
	} {
		a.VPN.SetRoutes(c.routes)
		if got := a.windowRoute(signInTraffic(c.site)); (got != nil) != c.throughs {
			t.Errorf("with %+v the window for %s goes through the VPN: %v, want %v", c.routes, c.site.ID, got != nil, c.throughs)
		}
	}
}
