package httpx

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/url"

	"golang.org/x/net/proxy"
)

// DialVia is DialContext through the proxy next names for an HTTPS request to
// address, and DialContext itself where it names none. A proxy resolves the
// name on its own, so where it leads is checked here first.
func DialVia(ctx context.Context, next func(*http.Request) (*url.URL, error), network, address string) (net.Conn, error) {
	u, err := next(&http.Request{URL: &url.URL{Scheme: "https", Host: address}})
	if err != nil {
		return nil, err
	}
	if u == nil {
		return DialContext(ctx, network, address)
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if limit, ok := Confinement(ctx); ok && ScopeOfHost(ctx, host) > limit {
		return nil, fmt.Errorf("%w (%s)", ErrRefused, host)
	}
	direct := dialer(Options{DialTimeout: DefaultDialTimeout})
	switch u.Scheme {
	case "http", "https":
		return connectVia(ctx, direct, u, address)
	}
	socks, err := proxy.FromURL(u, direct)
	if err != nil {
		return nil, err
	}
	return socks.(proxy.ContextDialer).DialContext(ctx, network, address)
}

// connectVia asks the HTTP proxy at u for a tunnel to address.
func connectVia(ctx context.Context, d *net.Dialer, u *url.URL, address string) (net.Conn, error) {
	conn, err := d.DialContext(ctx, "tcp", proxyAddr(u))
	if err != nil {
		return nil, err
	}
	if u.Scheme == "https" {
		conn = tls.Client(conn, &tls.Config{ServerName: u.Hostname()})
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultResponseHeaderTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: address}, Host: address, Header: http.Header{}}
	if u.User != nil {
		pass, _ := u.User.Password()
		login := base64.StdEncoding.EncodeToString([]byte(u.User.Username() + ":" + pass))
		req.Header.Set("Proxy-Authorization", "Basic "+login)
	}
	err = req.Write(conn)
	var resp *http.Response
	if err == nil {
		resp, err = http.ReadResponse(bufio.NewReader(conn), req)
	}
	if err == nil && resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("the proxy %s answered %s", u.Host, resp.Status)
	}
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}
