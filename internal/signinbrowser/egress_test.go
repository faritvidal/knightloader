package signinbrowser

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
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
