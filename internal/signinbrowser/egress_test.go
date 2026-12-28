package signinbrowser

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/sitelogin"
)

// connectThrough asks the proxy at proxyAddr to tunnel to target and returns
// the status it answers.
func connectThrough(t *testing.T, proxyAddr, target string) int {
	t.Helper()
	c, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestTheWindowsProxyConnectsOnlyToTheInternet(t *testing.T) {
	here := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer here.Close()
	_, port, _ := net.SplitHostPort(here.Listener.Addr().String())
	names := map[string]string{"public.test": "203.0.113.7", "rebind.test": "127.0.0.1", "lan.test": "192.168.20.1"}
	e, err := startEgress(func(_ context.Context, host string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr(names[host])}, nil
	}, func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, here.Listener.Addr().String())
	})
	if err != nil {
		t.Fatal(err)
	}
	defer e.close()
	proxy := strings.TrimPrefix(e.url(), "http://")

	if code := connectThrough(t, proxy, "public.test:"+port); code != http.StatusOK {
		t.Errorf("a name on the internet answered %d, want the tunnel", code)
	}
	for _, target := range []string{"127.0.0.1", "[::1]", "localhost", "rebind.test", "lan.test", "192.168.20.1"} {
		if code := connectThrough(t, proxy, target+":"+port); code != http.StatusForbidden {
			t.Errorf("%s answered %d, want 403", target, code)
		}
	}

	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(mustURL(t, e.url()))}}
	for target, want := range map[string]int{"public.test": http.StatusOK, "rebind.test": http.StatusBadGateway} {
		resp, err := client.Get("http://" + target + ":" + port + "/")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("a page on %s through the proxy answered %d, want %d", target, resp.StatusCode, want)
		}
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// recordedRoute answers every name with a public address and every connection
// with one end of a pipe.
type recordedRoute struct {
	asked chan string
	far   chan net.Conn
}

func (r recordedRoute) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	r.asked <- "lookup " + host
	return []netip.Addr{netip.MustParseAddr("203.0.113.7")}, nil
}

func (r recordedRoute) DialContext(_ context.Context, _, address string) (net.Conn, error) {
	r.asked <- "dial " + address
	near, far := net.Pipe()
	r.far <- far
	return near, nil
}

func TestTheWindowGoesOutOnTheRouteOfItsSite(t *testing.T) {
	via := recordedRoute{asked: make(chan string, 2), far: make(chan net.Conn, 1)}
	m := NewManager(t.Context(), Config{
		Route: func(site sitelogin.Site) Route {
			if site.ID == "routed" {
				return via
			}
			return nil
		},
		resolve: func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("the machine's own") },
	})
	e, err := startEgress(m.ways(sitelogin.Site{ID: "routed"}))
	if err != nil {
		t.Fatal(err)
	}
	defer e.close()
	if code := connectThrough(t, strings.TrimPrefix(e.url(), "http://"), "hoster.test:443"); code != http.StatusOK {
		t.Fatalf("the route answered %d", code)
	}
	if got := []string{<-via.asked, <-via.asked}; !slices.Equal(got, []string{"lookup hoster.test", "dial 203.0.113.7:443"}) {
		t.Errorf("the route was asked %q", got)
	}
	resolve, _ := m.ways(sitelogin.Site{ID: "other"})
	if _, err := resolve(t.Context(), "hoster.test"); err == nil {
		t.Error("a site without a route was resolved on somebody else's")
	}
}

func TestDroppingEndsWhatTheWindowHasOpen(t *testing.T) {
	via := recordedRoute{asked: make(chan string, 2), far: make(chan net.Conn, 1)}
	m := NewManager(t.Context(), Config{Route: func(sitelogin.Site) Route { return via }})
	e, err := startEgress(m.ways(sitelogin.Site{}))
	if err != nil {
		t.Fatal(err)
	}
	defer e.close()
	c, err := e.dial(t.Context(), "tcp", "hoster.test:443")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	e.drop()
	if _, err := (<-via.far).Read(make([]byte, 1)); err == nil {
		t.Error("the connection goes on")
	}
}

func TestRedialEndsTheConnectionsOfTheOpenWindow(t *testing.T) {
	h := newHarness(t)
	via := recordedRoute{asked: make(chan string, 2), far: make(chan net.Conn, 1)}
	h.m.cfg.Route = func(sitelogin.Site) Route { return via }
	f := h.open(t, "patreon")
	i := slices.IndexFunc(f.args, func(a string) bool { return strings.HasPrefix(a, "--proxy-server=") })
	c, err := net.Dial("tcp", strings.TrimPrefix(f.args[i], "--proxy-server=http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprint(c, "CONNECT hoster.test:443 HTTP/1.1\r\nHost: hoster.test:443\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	far := <-via.far
	h.m.Redial()
	_ = far.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := far.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("reading from the window's connection gave %v, want it ended", err)
	}
}
