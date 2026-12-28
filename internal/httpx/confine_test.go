package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"
)

func TestScopeOf(t *testing.T) {
	cases := map[string]Scope{
		"93.184.216.34":    ScopePublic,
		"2606:4700::1111":  ScopePublic,
		"127.0.0.1":        ScopeLocal,
		"::1":              ScopeLocal,
		"::ffff:127.0.0.1": ScopeLocal,
		"0.0.0.0":          ScopeLocal,
		"10.1.2.3":         ScopeLocal,
		"192.168.1.1":      ScopeLocal,
		"fd12:3456::1":     ScopeLocal,
		"100.100.1.1":      ScopeLocal,
		"169.254.169.254":  ScopeInternal,
		"fe80::1":          ScopeInternal,
		"fd00:ec2::254":    ScopeInternal,
		"100.100.100.200":  ScopeInternal,
		"224.0.0.1":        ScopeInternal,
	}
	for addr, want := range cases {
		if got := ScopeOf(netip.MustParseAddr(addr)); got != want {
			t.Errorf("ScopeOf(%s) = %d, want %d", addr, got, want)
		}
	}
}

func TestAConfinedRequestStopsAtItsScope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	c := New(Options{Proxy: NoProxy})

	get := func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.Do(req)
		if err == nil {
			resp.Body.Close()
		}
		return err
	}
	ctx := context.Background()
	if err := get(Confine(ctx, ScopePublic)); !errors.Is(err, ErrRefused) {
		t.Errorf("a request confined to public addresses reached loopback: %v", err)
	}
	if err := get(Confine(Confine(ctx, ScopePublic), ScopeLocal)); !errors.Is(err, ErrRefused) {
		t.Errorf("a second confinement widened the first: %v", err)
	}
	if err := get(Confine(ctx, ScopeLocal)); err != nil {
		t.Errorf("a request confined to the LAN could not reach loopback: %v", err)
	}
	if err := get(ctx); err != nil {
		t.Errorf("an unconfined request failed: %v", err)
	}
}

// A name a class proxy carries into the VPN tunnel is resolved there, so
// looking it up here first would tell the local resolver every host the
// tunnel was meant to hide.
func TestANameTheClassProxyCarriesIsNotLookedUpHere(t *testing.T) {
	const tunnel Class = "confine-test-tunnel"
	reached := make(chan string, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached <- r.URL.Hostname()
	}))
	defer proxy.Close()
	pu, _ := url.Parse(proxy.URL)
	SetClassProxy(tunnel, pu)
	defer SetClassProxy(tunnel, nil)

	if s := ScopeOfHostFor(context.Background(), tunnel, "localhost"); s != ScopePublic {
		t.Errorf("ScopeOfHostFor(localhost) = %d, want public without a local lookup", s)
	}
	if s := ScopeOfHostFor(context.Background(), tunnel, "127.0.0.1"); s != ScopeLocal {
		t.Errorf("ScopeOfHostFor(127.0.0.1) = %d, want an address literal placed as it is", s)
	}

	c := New(Options{Class: tunnel})
	req, _ := http.NewRequestWithContext(Confine(context.Background(), ScopePublic), http.MethodGet, "http://localhost/page", nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("the confined request was refused before it reached the tunnel: %v", err)
	}
	resp.Body.Close()
	if got := <-reached; got != "localhost" {
		t.Errorf("the proxy was asked for %q", got)
	}
}

func TestTheLimitOfAHostIsItsOutermostAddress(t *testing.T) {
	inside, outside := netip.MustParseAddr("192.168.1.20"), netip.MustParseAddr("203.0.113.9")
	for _, tc := range []struct {
		addrs []netip.Addr
		want  Scope
	}{
		{nil, ScopePublic},
		{[]netip.Addr{inside}, ScopeLocal},
		{[]netip.Addr{inside, outside}, ScopePublic},
	} {
		if got := outermost(tc.addrs); got != tc.want {
			t.Errorf("outermost(%v) = %v, want %v", tc.addrs, got, tc.want)
		}
	}
	if got := LimitOfHost(t.Context(), "192.168.1.20"); got != ScopeLocal {
		t.Errorf("LimitOfHost of a LAN address = %v, want local", got)
	}
}

func TestAnInternetClientStaysOutOfTheHomeNetwork(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	pu, _ := url.Parse(srv.URL)
	for name, proxy := range map[string]func(*http.Request) (*url.URL, error){
		"direct": NoProxy, "through a proxy": http.ProxyURL(pu),
	} {
		resp, err := New(Options{Internet: true, Proxy: proxy}).Get(srv.URL)
		if err == nil {
			resp.Body.Close()
		}
		if !errors.Is(err, ErrRefused) {
			t.Errorf("%s: a request to loopback got %v, want it refused", name, err)
		}
	}
}
