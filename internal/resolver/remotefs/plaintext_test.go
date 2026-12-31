package remotefs

import (
	"context"
	"errors"
	"net"
	"testing"
)

func TestAStoredPasswordTravelsUnencryptedOnlyOnTheLocalNetwork(t *testing.T) {
	stored := Login{Username: "u", Password: "p"}
	for _, c := range []struct {
		name    string
		t       Target
		login   Login
		wantTLS bool
		wantErr error
	}{
		{name: "ftp on the internet goes over TLS", t: Target{Kind: KindFTP, Host: "203.0.113.7", Port: portFTP}, login: stored, wantTLS: true},
		{name: "webdav on the internet is refused", t: Target{Kind: KindWebDAV, Host: "203.0.113.7", Port: portHTTP}, login: stored, wantErr: ErrPlaintextLogin},
		{name: "ftp on the local network", t: Target{Kind: KindFTP, Host: "192.168.1.20", Port: portFTP}, login: stored},
		{name: "webdav on this machine", t: Target{Kind: KindWebDAV, Host: "127.0.0.1", Port: portHTTP}, login: stored},
		{name: "anonymous ftp on the internet", t: Target{Kind: KindFTP, Host: "203.0.113.7", Port: portFTP}, login: Login{Username: "u"}},
		{name: "webdavs on the internet", t: Target{Kind: KindWebDAV, Host: "203.0.113.7", Port: portHTTPS, TLS: true}, login: stored, wantTLS: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := encrypted(context.Background(), c.t, c.login)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
			if err == nil && got.TLS != c.wantTLS {
				t.Errorf("TLS = %v, want %v", got.TLS, c.wantTLS)
			}
		})
	}
}

func TestAPasswordForPlainFTPReachesNoAddressOnTheInternet(t *testing.T) {
	public := &net.TCPAddr{IP: net.IPv4(203, 0, 113, 7), Port: 21}
	near, far := net.Pipe()
	t.Cleanup(func() { _ = far.Close() })
	dial := localOnly(func(string, string) (net.Conn, error) { return addressed{near, public}, nil })
	if _, err := dial("tcp", "nas.example:21"); !errors.Is(err, ErrPlaintextLogin) {
		t.Errorf("dialled with %v, want ErrPlaintextLogin", err)
	}
}

type addressed struct {
	net.Conn
	at net.Addr
}

func (a addressed) RemoteAddr() net.Addr { return a.at }
