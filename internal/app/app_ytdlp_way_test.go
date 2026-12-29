package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"golang.org/x/net/proxy"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// noSystemProxy takes the proxies of whoever runs the tests out of the
// environment.
func noSystemProxy(t *testing.T) {
	t.Helper()
	for _, name := range []string{"http_proxy", "https_proxy", "all_proxy", "no_proxy", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY"} {
		t.Setenv(name, "")
	}
}

func proxyFor(t *testing.T, address string) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	p, err := systemProxy()(&http.Request{URL: u})
	if err != nil {
		t.Fatal(err)
	}
	if p == nil {
		return ""
	}
	return p.String()
}

func TestYtdlpFindsTheProxiesOfTheEnvironment(t *testing.T) {
	noSystemProxy(t)
	t.Setenv("HTTP_PROXY", "http://plain.example:3128")
	t.Setenv("NO_PROXY", "direct.example")
	if got := proxyFor(t, "https://video.example/"); got != "http://plain.example:3128" {
		t.Errorf("https without a proxy of its own goes through %q", got)
	}
	if got := proxyFor(t, "http://direct.example/"); got != "" {
		t.Errorf("an exception goes through %q", got)
	}
	t.Setenv("HTTPS_PROXY", "http://secure.example:3128")
	if got := proxyFor(t, "https://video.example/"); got != "http://secure.example:3128" {
		t.Errorf("https goes through %q", got)
	}
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("ALL_PROXY", "socks5://all.example:1080")
	if got := proxyFor(t, "http://video.example/"); got != "socks5://all.example:1080" {
		t.Errorf("http goes through %q", got)
	}
}

func TestAWaySendsPlainRequestsThroughTheSystemsProxy(t *testing.T) {
	a := newAccountsTestApp(t)
	var asked atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { asked.Store(r.RequestURI) }))
	defer upstream.Close()
	noSystemProxy(t)
	t.Setenv("HTTP_PROXY", upstream.URL)
	way, err := a.ytdlpWay(httpx.ScopePublic, false)
	if err != nil {
		t.Fatal(err)
	}
	defer way.Close()
	c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(way.Proxy)}}
	resp, err := c.Get("http://203.0.113.9/v")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if asked.Load() != "http://203.0.113.9/v" {
		t.Errorf("the system's proxy was asked for %v (%s)", asked.Load(), resp.Status)
	}
	resp, err = c.Get("http://192.168.1.1/v")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway || asked.Load() != "http://203.0.113.9/v" {
		t.Errorf("an address at home got %s, and the system's proxy was asked for %v", resp.Status, asked.Load())
	}
}

func TestTheWebSocketsOfARunKeepToItsLimit(t *testing.T) {
	a := newAccountsTestApp(t)
	noSystemProxy(t)
	home := httptest.NewServer(http.NotFoundHandler())
	defer home.Close()
	for limit, reaches := range map[httpx.Scope]bool{httpx.ScopePublic: false, httpx.ScopeLocal: true} {
		way, err := a.ytdlpWay(limit, true)
		if err != nil {
			t.Fatal(err)
		}
		d, err := proxy.FromURL(way.Sockets, proxy.Direct)
		if err != nil {
			t.Fatal(err)
		}
		conn, err := d.Dial("tcp", home.Listener.Addr().String())
		if (err == nil) != reaches {
			t.Errorf("with the limit %d the socket to this machine gave %v", limit, err)
		}
		if err == nil {
			conn.Close()
		}
		way.Close()
		if _, err := d.Dial("tcp", home.Listener.Addr().String()); err == nil {
			t.Error("the way still opens sockets after its run")
		}
	}
}

func TestARunKeepsToTheReachItsLinkWasAddedWith(t *testing.T) {
	a := newAccountsTestApp(t)
	a.mu.Lock()
	a.tasks["page"] = &core.Task{ID: "page", URL: "http://192.168.1.5/v", Reach: reachOf(&publicOnly)}
	a.tasks["typed"] = &core.Task{ID: "typed", URL: "http://192.168.1.6/v"}
	a.mu.Unlock()
	if limit, ok := httpx.Confinement(a.ytdlpReach(context.Background(), "page")); !ok || limit != httpx.ScopePublic {
		t.Errorf("a link a page brought is held to %d, %v", limit, ok)
	}
	if _, ok := httpx.Confinement(a.ytdlpReach(context.Background(), "typed")); ok {
		t.Error("a link somebody typed is held to more than its own address")
	}
	if !a.heldToInternet("http://192.168.1.5/v") || a.heldToInternet("http://192.168.1.6/v") {
		t.Error("the probes do not keep to the reach of their links")
	}
}
