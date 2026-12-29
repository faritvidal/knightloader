package signinbrowser

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// egress is the proxy Chromium sends every connection through, WebSockets
// included, which the DevTools protocol never pauses for the guard. It
// resolves each name itself and connects to the address it checked, so a
// name cannot answer the internet to a check and this machine or the LAN to
// the connection.
type egress struct {
	ln      net.Listener
	srv     *http.Server
	resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	connect func(ctx context.Context, network, address string) (net.Conn, error)
	forward *httputil.ReverseProxy

	mu    sync.Mutex
	open  map[*outgoing]struct{}
	drops int
}

// outgoing is a connection drop can end until it closes by itself.
type outgoing struct {
	net.Conn
	e *egress
}

func (o *outgoing) Close() error {
	o.e.mu.Lock()
	delete(o.e.open, o)
	o.e.mu.Unlock()
	return o.Conn.Close()
}

// drop ends every connection that is open, and has the ones still being made
// start over.
func (e *egress) drop() {
	e.mu.Lock()
	e.drops++
	open := slices.Collect(maps.Keys(e.open))
	e.mu.Unlock()
	for _, o := range open {
		_ = o.Close()
	}
}

func startEgress(resolve func(context.Context, string) ([]netip.Addr, error), connect func(context.Context, string, string) (net.Conn, error)) (*egress, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	e := &egress{ln: ln, resolve: resolve, connect: connect, open: map[*outgoing]struct{}{}}
	e.forward = &httputil.ReverseProxy{
		Rewrite:   func(*httputil.ProxyRequest) {},
		Transport: &http.Transport{DialContext: e.dial, ForceAttemptHTTP2: false},
	}
	e.srv = &http.Server{Handler: e, ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = e.srv.Serve(ln) }()
	return e, nil
}

// url is the address Chromium is told to proxy through.
func (e *egress) url() string { return "http://" + e.ln.Addr().String() }

func (e *egress) close() { _ = e.srv.Close() }

func (e *egress) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		e.tunnel(w, r)
		return
	}
	if r.URL.Scheme != "http" || r.URL.Host == "" {
		http.Error(w, "not a proxy request", http.StatusBadRequest)
		return
	}
	e.forward.ServeHTTP(w, r)
}

func (e *egress) tunnel(w http.ResponseWriter, r *http.Request) {
	up, err := e.dial(r.Context(), "tcp", r.Host)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = up.Close()
		http.Error(w, "cannot tunnel", http.StatusInternalServerError)
		return
	}
	down, buf, err := hj.Hijack()
	if err != nil {
		_ = up.Close()
		return
	}
	if _, err := io.WriteString(down, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		_ = up.Close()
		_ = down.Close()
		return
	}
	var once sync.Once
	done := func() {
		once.Do(func() {
			_ = up.Close()
			_ = down.Close()
		})
	}
	go func() {
		_, _ = io.Copy(up, buf)
		done()
	}()
	_, _ = io.Copy(down, up)
	done()
}

var errInside = errors.New("signinbrowser: the sign-in window reaches neither this machine nor the LAN")

// dial connects to address when every address its host resolves to is on
// the internet, and to the first of them.
func (e *egress) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	e.mu.Lock()
	drops := e.drops
	e.mu.Unlock()
	var addrs []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{a}
	} else if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return nil, errInside
	} else if addrs, err = e.resolve(ctx, host); err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("signinbrowser: %s has no address", host)
	}
	for _, a := range addrs {
		if httpx.ScopeOf(a) != httpx.ScopePublic {
			return nil, fmt.Errorf("%w (%s is %s)", errInside, host, a)
		}
	}
	c, err := e.connect(ctx, network, net.JoinHostPort(addrs[0].Unmap().String(), port))
	if err != nil {
		return nil, err
	}
	o := &outgoing{Conn: c, e: e}
	e.mu.Lock()
	dropped := e.drops != drops
	if !dropped {
		e.open[o] = struct{}{}
	}
	e.mu.Unlock()
	if dropped {
		_ = c.Close()
		return e.dial(ctx, network, address)
	}
	return o, nil
}
