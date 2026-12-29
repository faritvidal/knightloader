package httpx

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// connectProxy is a proxy that takes CONNECT with the login u:p and sends
// every tunnel to target.
func connectProxy(t *testing.T, target string) *url.URL {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "files.example:443" {
			http.Error(w, "unexpected "+r.Method+" "+r.Host, http.StatusBadRequest)
			return
		}
		if r.Header.Get("Proxy-Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("u:p")) {
			http.Error(w, "login", http.StatusProxyAuthRequired)
			return
		}
		up, err := net.Dial("tcp", target)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer up.Close()
		w.WriteHeader(http.StatusOK)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		go func() { _, _ = io.Copy(up, conn) }()
		_, _ = io.Copy(conn, up)
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestDialViaGoesThroughTheProxyWithItsLogin(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "from the origin")
	}))
	defer origin.Close()
	u := connectProxy(t, origin.Listener.Addr().String())

	u.User = url.UserPassword("u", "p")
	conn, err := DialVia(t.Context(), http.ProxyURL(u), "tcp", "files.example:443")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = io.WriteString(conn, "GET / HTTP/1.0\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if body, _ := io.ReadAll(resp.Body); string(body) != "from the origin" {
		t.Errorf("the tunnel led to %q", body)
	}

	u.User = nil
	if _, err := DialVia(t.Context(), http.ProxyURL(u), "tcp", "files.example:443"); err == nil || !strings.Contains(err.Error(), "407") {
		t.Errorf("a proxy that wants a login gave %v", err)
	}
}

func TestDialViaHoldsToTheConfinement(t *testing.T) {
	asked := false
	proxy := func(*http.Request) (*url.URL, error) {
		asked = true
		return url.Parse("http://127.0.0.1:1")
	}
	ctx := Confine(context.Background(), ScopePublic)
	if _, err := DialVia(ctx, proxy, "tcp", "192.168.1.1:80"); !errors.Is(err, ErrRefused) || !asked {
		t.Errorf("through a proxy: %v", err)
	}
	none := func(*http.Request) (*url.URL, error) { return nil, nil }
	if _, err := DialVia(ctx, none, "tcp", "127.0.0.1:1"); !errors.Is(err, ErrRefused) {
		t.Errorf("without a proxy: %v", err)
	}
}
