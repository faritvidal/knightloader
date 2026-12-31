package api

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/parleyport/kit/group"
)

// A phone reads a file over the local network by calling the instance there.
// The desktop app takes no connections, and a container behind Docker's bridge
// does not know its own address, so there the phone opens a port for as long
// as it reads and has the instance connect to it. The phone then makes its
// direct calls on the connections it got.

const (
	// dialBackConns is how many connections an instance keeps open to a phone,
	// which is as many streams as kit/group sends at once.
	dialBackConns   = 2
	dialBackTimeout = 5 * time.Second
	// dialBackIdle is how long a connection waits for a call. The phone asks
	// again when it needs one after that.
	dialBackIdle = time.Minute
)

// dialBackToken is what a phone tells the instance's connections by from those
// of anybody else on its network.
var dialBackToken = regexp.MustCompile(`^[0-9a-f]{32}$`)

// dialBacks holds the connections this instance made to phones.
type dialBacks struct {
	a       *app.App
	calls   http.Handler
	allowed func(netip.AddrPort) bool

	mu   sync.Mutex
	ends map[string]context.CancelFunc
}

func newDialBacks(a *app.App, calls http.Handler) *dialBacks {
	return &dialBacks{a: a, calls: calls, allowed: onPrivateNetwork, ends: map[string]context.CancelFunc{}}
}

func onPrivateNetwork(to netip.AddrPort) bool {
	return to.Addr().IsPrivate() && to.Port() != 0
}

// ServeHTTP takes a phone's request to be connected to. It answers before
// connecting, so the answer does not tell which ports of the network are open.
func (d *dialBacks) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, _ := memberOf(r)
	if !fromPhone(r) {
		writeRefusal(w, http.StatusForbidden, "notFromPhone", "the instance connects only to a phone of its group", nil)
		return
	}
	var ask struct {
		Address string `json:"address"`
		Token   string `json:"token"`
	}
	if !decodeJSON(w, r, &ask) {
		return
	}
	to, err := netip.ParseAddrPort(ask.Address)
	if err != nil || !d.allowed(to) || !dialBackToken.MatchString(ask.Token) {
		http.Error(w, "address must be one on the local network with its port, and token 32 hex digits", http.StatusBadRequest)
		return
	}
	d.connect(c.ID, to, ask.Token)
	w.WriteHeader(http.StatusAccepted)
}

// connect keeps connections open to phone at to, in place of the ones to an
// address it gave before.
func (d *dialBacks) connect(phone string, to netip.AddrPort, token string) {
	ctx, cancel := context.WithCancel(d.a.Context())
	d.mu.Lock()
	if end := d.ends[phone]; end != nil {
		end()
	}
	d.ends[phone] = cancel
	d.mu.Unlock()
	for range dialBackConns {
		d.a.Go(func() {
			for d.answer(ctx, to, token) {
			}
		})
	}
}

// answer connects to the phone at to and answers one direct call there. It
// reports whether a call came.
func (d *dialBacks) answer(ctx context.Context, to netip.AddrPort, token string) bool {
	dialer := net.Dialer{Timeout: dialBackTimeout}
	c, err := dialer.DialContext(ctx, "tcp", to.String())
	if err != nil {
		return false
	}
	_ = c.SetWriteDeadline(time.Now().Add(dialBackTimeout))
	if _, err := io.WriteString(c, token+"\n"); err != nil {
		_ = c.Close()
		return false
	}
	_ = c.SetWriteDeadline(time.Time{})

	var called atomic.Bool
	serve := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != group.DirectPath {
			http.NotFound(w, r)
			return
		}
		called.Store(true)
		d.calls.ServeHTTP(w, r)
	}
	ln := listenerOf(c)
	srv := &http.Server{
		Handler:           http.HandlerFunc(serve),
		ReadHeaderTimeout: dialBackIdle,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          log.New(io.Discard, "", 0),
		ConnState: func(_ net.Conn, s http.ConnState) {
			if s == http.StateClosed {
				_ = ln.Close()
			}
		},
	}
	srv.SetKeepAlivesEnabled(false)
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	_ = srv.Serve(ln)
	return called.Load()
}

// connListener is a listener that accepts the one connection it was made of
// and is done once closed.
type connListener struct {
	conns chan net.Conn
	addr  net.Addr
	once  sync.Once
}

func listenerOf(c net.Conn) *connListener {
	l := &connListener{conns: make(chan net.Conn, 1), addr: c.LocalAddr()}
	l.conns <- c
	return l
}

func (l *connListener) Accept() (net.Conn, error) {
	c, ok := <-l.conns
	if !ok {
		return nil, net.ErrClosed
	}
	return c, nil
}

func (l *connListener) Close() error {
	l.once.Do(func() { close(l.conns) })
	return nil
}

func (l *connListener) Addr() net.Addr { return l.addr }
