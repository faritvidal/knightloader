package netproxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

func passServer(t *testing.T) *Server {
	t.Helper()
	s, err := StartPasses()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func clientOf(u *url.URL) *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:             http.ProxyURL(u),
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
		DisableKeepAlives: true,
	}}
}

func origins(t *testing.T) []string {
	t.Helper()
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") })
	plain, secure := httptest.NewServer(h), httptest.NewTLSServer(h)
	t.Cleanup(plain.Close)
	t.Cleanup(secure.Close)
	return []string{plain.URL, secure.URL}
}

func TestOnlyAPassThatIsNotRevokedGetsThrough(t *testing.T) {
	s := passServer(t)
	p := s.Grant(Way{Limit: httpx.ScopeLocal, Dial: httpx.DialContext})
	for _, origin := range origins(t) {
		resp, err := clientOf(p.URL()).Get(origin)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(body) != "hello" {
			t.Errorf("%s through the pass: %s %q", origin, resp.Status, body)
		}
	}
	other := s.Grant(Way{Limit: httpx.ScopeLocal, Dial: httpx.DialContext})
	other.Revoke()
	stranger := *p.URL()
	stranger.User = nil
	for name, u := range map[string]*url.URL{"no login": &stranger, "a revoked pass": other.URL()} {
		for _, origin := range origins(t) {
			resp, err := clientOf(u).Get(origin)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode == http.StatusProxyAuthRequired {
					continue
				}
				t.Errorf("%s got %s from %s", name, resp.Status, origin)
			} else if !strings.Contains(err.Error(), "Proxy Authentication Required") {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

func TestAPassHoldsItsClientToItsLimit(t *testing.T) {
	s := passServer(t)
	p := s.Grant(Way{Limit: httpx.ScopePublic, Dial: httpx.DialContext})
	for _, origin := range origins(t) {
		resp, err := clientOf(p.URL()).Get(origin)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadGateway {
				t.Errorf("%s answered %s to a client kept to the internet", origin, resp.Status)
			}
		}
	}
}

func TestAPassDialsOnlyItsOwnWay(t *testing.T) {
	s := passServer(t)
	dialled := map[string]int{}
	way := func(name string) Way {
		return Way{Limit: httpx.ScopeLocal, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			dialled[name]++
			return httpx.DialContext(ctx, network, address)
		}}
	}
	origin := origins(t)[0]
	for _, name := range []string{"first", "second"} {
		resp, err := clientOf(s.Grant(way(name)).URL()).Get(origin)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	if dialled["first"] != 1 || dialled["second"] != 1 {
		t.Errorf("the two ways were dialled %v, want one each", dialled)
	}
}

func TestTheReasonOfAFailedDialIsInTheStatusLine(t *testing.T) {
	s := passServer(t)
	p := s.Grant(Way{Dial: func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("no such host\r\nX-Else: ü")
	}})
	for _, request := range []string{"CONNECT a.example:443 HTTP/1.1\r\nHost: a.example:443", "GET http://a.example/ HTTP/1.1\r\nHost: a.example"} {
		conn, err := net.Dial("tcp", s.Addr())
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(conn, "%s\r\nProxy-Authorization: %s\r\n\r\n", request, p.auth)
		status, _ := bufio.NewReader(conn).ReadString('\n')
		conn.Close()
		if !strings.HasPrefix(status, "HTTP/1.1 502 ") || !strings.Contains(status, "no such host  X-Else:  ") {
			t.Errorf("%.8s was answered with %q", request, status)
		}
	}
}
