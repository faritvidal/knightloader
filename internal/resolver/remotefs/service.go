package remotefs

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Service is what a stored login is for: a protocol, named by the scheme of
// its links, on one port. The zero Service is a login filed under the host
// alone, which goes to whichever service of that host a link names.
type Service struct {
	Protocol string
	Port     int
}

var defaultPorts = map[string]int{
	"ftp": portFTP, "ftps": portFTP, "sftp": portSFTP, "webdav": portHTTP, "webdavs": portHTTPS,
}

// Account is the account id a login for s on host is filed under, such as
// "sftp://box.example.net:22", or the host alone for the zero Service.
func (s Service) Account(host string) string {
	if s == (Service{}) {
		return host
	}
	return s.Protocol + "://" + net.JoinHostPort(host, strconv.Itoa(s.Port))
}

// ParseAccount reads the account id of a server login: a host, or a link to a
// server, whose path is dropped and whose missing port is the protocol's own.
func ParseAccount(id string) (host string, s Service, err error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if !strings.Contains(id, "://") {
		return id, Service{}, nil
	}
	u, err := url.Parse(id)
	if err != nil || u.Hostname() == "" {
		return "", Service{}, fmt.Errorf("remotefs: %q names no server", id)
	}
	s = Service{Protocol: u.Scheme, Port: defaultPorts[u.Scheme]}
	if s.Port == 0 {
		return "", Service{}, fmt.Errorf("remotefs: %q is not a protocol this handles", u.Scheme)
	}
	if p := u.Port(); p != "" {
		if s.Port, err = strconv.Atoi(p); err != nil || s.Port < 1 || s.Port > 65535 {
			return "", Service{}, fmt.Errorf("remotefs: %q is not a port", p)
		}
	}
	return u.Hostname(), s, nil
}

// Service is the service t is on.
func (t Target) Service() Service {
	protocol := string(t.Kind)
	if t.Kind == KindWebDAV && t.TLS {
		protocol = "webdavs"
	}
	return Service{Protocol: protocol, Port: t.Port}
}

// Logins is an Accounts backed by a map from account id to login.
type Logins map[string]Login

// Login prefers a login stored for exactly t's service. FTP and FTPS on one
// port are one service, and Dial encrypts a login stored for FTPS either way.
// A WebDAV login stored for https is not found for a plaintext link.
func (m Logins) Login(t Target) (Login, bool) {
	own := t.Service()
	fits := []Service{own}
	switch own.Protocol {
	case "ftp":
		fits = append(fits, Service{"ftps", own.Port})
	case "ftps":
		fits = append(fits, Service{"ftp", own.Port})
	case "webdavs":
		fits = append(fits, Service{"webdav", own.Port})
	}
	host := strings.ToLower(t.Host)
	for _, s := range append(fits, Service{}) {
		if l, ok := m[s.Account(host)]; ok {
			l.For = s
			return l, true
		}
	}
	return Login{}, false
}

// Knows reports whether a login is stored for any service of host.
func (m Logins) Knows(host string) bool {
	for id := range m {
		if h, _, err := ParseAccount(id); err == nil && strings.EqualFold(h, host) {
			return true
		}
	}
	return false
}
