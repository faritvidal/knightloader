package netproxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/throttle"
)

// DialFunc connects to address, held to the confinement of ctx.
type DialFunc func(ctx context.Context, network, address string) (net.Conn, error)

// Way is how what one client asks for leaves the machine.
type Way struct {
	// Limit is how far inside the network the client gets.
	Limit httpx.Scope
	Dial  DialFunc
	// Plain carries the requests for http addresses, over Dial where it is nil.
	Plain *http.Transport
}

// Pass lets one client through a server started with StartPasses, on a way of
// its own.
type Pass struct {
	s    *Server
	user *url.Userinfo
	auth string
	way  Way
}

// StartPasses brings up a proxy that lets nobody through without a Pass. It
// meters nothing.
func StartPasses() (*Server, error) {
	return start(throttle.New(), idleTimeout, nil)
}

// Grant issues a pass for way.
func (s *Server) Grant(way Way) *Pass {
	if way.Plain == nil {
		way.Plain = newTransport(way.Dial, idleTimeout)
	}
	// Without this the length of a compressed file is lost on the way.
	way.Plain.DisableCompression = true
	p := &Pass{s: s, way: way}
	p.user, p.auth = newLogin()
	s.mu.Lock()
	s.passes[p.auth] = p
	s.mu.Unlock()
	return p
}

// URL is the proxy as the pass's client is pointed at it.
func (p *Pass) URL() *url.URL {
	return &url.URL{Scheme: "http", User: p.user, Host: p.s.Addr()}
}

// Revoke ends the pass.
func (p *Pass) Revoke() {
	p.s.mu.Lock()
	delete(p.s.passes, p.auth)
	p.s.mu.Unlock()
	p.way.Plain.CloseIdleConnections()
}

// badGateway answers that err kept the proxy from the server. yt-dlp repeats
// nothing of such an answer but its status line, so the client of a pass finds
// the reason there.
func (s *Server) badGateway(w http.ResponseWriter, err error) {
	if s.passes == nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	conn, buf, herr := http.NewResponseController(w).Hijack()
	if herr != nil {
		return
	}
	defer conn.Close()
	reason := strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return ' '
		}
		return r
	}, err.Error())
	fmt.Fprintf(buf, "HTTP/1.1 502 %s\r\nContent-Length: 0\r\nConnection: close\r\n\r\n", reason)
	_ = buf.Flush()
}
