package remotefs

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/textproto"
	"path"
	"strings"
	"time"

	"github.com/jlaffaye/ftp"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// ftpTimeout bounds the dial and every command afterwards: enough for a
// distant seedbox listing thousands of entries, short enough that a silent
// server cannot hold a download slot for long.
const ftpTimeout = 45 * time.Second

const (
	// maxReplies caps what a server says on the control connection. A folder
	// walk or a check of many links takes some hundred bytes per file.
	maxReplies = 16 << 20
	// maxReply is how much of a refusal goes into the error.
	maxReply = 300
)

// ftpFS is one logged-in FTP or FTPS connection. The library allows one
// transfer per connection at a time, so each download gets its own connection
// and Resolver.Check walks a host's links in sequence.
type ftpFS struct {
	c *ftp.ServerConn
	// open is the data connection a Read streams from. Close closes it
	// before the control connection, or the transfer hangs.
	open io.Closer
	// listing is set while a folder is listed.
	listing bool
}

// anonymousLogin is the login for a public archive: "anonymous", with an
// address-shaped password that identifies nobody.
var anonymousLogin = Login{Username: "anonymous", Password: "knightloader@invalid"}

func (d Dialer) dialFTP(ctx context.Context, t Target, login Login) (FS, error) {
	var cfg *tls.Config
	if t.TLS {
		cfg = ftpTLSConfig(t.Host)
	}
	fs := &ftpFS{}
	dial := d.ftpConnections(ctx, t, cfg, &fs.listing)
	if login.Password != "" && !t.TLS {
		dial = localOnly(dial)
	}
	opts := []ftp.DialOption{ftp.DialWithDialFunc(dial)}
	switch {
	case t.ImplicitTLS:
		opts = append(opts, ftp.DialWithTLS(cfg))
	case t.TLS:
		opts = append(opts, ftp.DialWithExplicitTLS(cfg))
	}
	c, err := ftp.Dial(t.Addr(), opts...)
	if err != nil {
		return nil, DialError("ftp", t.Addr(), err)
	}
	if login == (Login{}) {
		login = anonymousLogin
	}
	if login.Username == "" {
		login.Username = anonymousLogin.Username
	}
	if err := c.Login(login.Username, login.Password); err != nil {
		_ = c.Quit()
		return nil, ftpError(t, "/", err)
	}
	fs.c = c
	return fs, nil
}

// localOnly refuses a connection to an address on the internet, where a name
// that was local when the login was cleared for plain FTP may lead instead.
func localOnly(dial func(network, address string) (net.Conn, error)) func(network, address string) (net.Conn, error) {
	return func(network, address string) (net.Conn, error) {
		conn, err := dial(network, address)
		if err != nil {
			return nil, err
		}
		if at, ok := netip.AddrFromSlice(ipOf(conn)); ok && httpx.ScopeOf(at) == httpx.ScopePublic {
			_ = conn.Close()
			return nil, ErrPlaintextLogin
		}
		return conn, nil
	}
}

// ftpConnections opens the control connection of one login and then its data
// connections. The server names the address of each data connection, which may
// lie no further inside the network than the server itself. The library leaves
// the encryption to whoever dials, apart from the AUTH TLS of the control
// connection. listing says that the next data connection carries a folder's
// listing, which is kept in memory whole.
func (d Dialer) ftpConnections(ctx context.Context, t Target, cfg *tls.Config, listing *bool) func(network, address string) (net.Conn, error) {
	control := true
	return func(_, address string) (net.Conn, error) {
		conn, err := d.connect(ctx, address, ftpTimeout)
		if err != nil {
			return nil, err
		}
		conn.wait = ftpTimeout
		if *listing {
			conn.most = maxListingBytes
		}
		if control {
			control = false
			conn.most = maxReplies
			if at, ok := netip.AddrFromSlice(ipOf(conn)); ok {
				ctx = httpx.Confine(ctx, httpx.ScopeOf(at))
			}
			if !t.ImplicitTLS {
				return conn, nil
			}
		}
		if cfg == nil {
			return conn, nil
		}
		return tls.Client(conn, cfg), nil
	}
}

func ipOf(c net.Conn) net.IP {
	if at, ok := c.RemoteAddr().(*net.TCPAddr); ok {
		return at.IP
	}
	return nil
}

// ftpTLSConfig is the TLS setup of one FTPS login, which the library uses for
// the control connection and every data connection. vsftpd, ProFTPD and
// FileZilla Server by default accept a data connection only when it resumes
// the control connection's session, so the config carries a session cache.
// ServerName is set so certificate checks use the host name.
func ftpTLSConfig(host string) *tls.Config {
	return &tls.Config{
		ServerName:         host,
		MinVersion:         tls.VersionTLS12,
		ClientSessionCache: tls.NewLRUClientSessionCache(1),
	}
}

func (f *ftpFS) Close() error {
	if f.open != nil {
		_ = f.open.Close()
		f.open = nil
	}
	return f.c.Quit()
}

// Stat asks the server what a path is by listing its parent. MLST (the
// library's GetEntry) is refused by many servers, vsftpd's default setup
// among them, while every server that serves files can LIST. The root has no
// parent and is a directory.
func (f *ftpFS) Stat(ctx context.Context, p string) (Entry, error) {
	if p == "/" {
		return Entry{Name: "/", Dir: true}, nil
	}
	parent, name := path.Split(strings.TrimSuffix(p, "/"))
	entries, err := f.list(ctx, parent)
	if err != nil {
		return Entry{}, err
	}
	for _, e := range entries {
		if e.Name == name {
			return e, nil
		}
	}
	return Entry{}, fmt.Errorf("remotefs: ftp %s: %w", p, ErrNotFound)
}

func (f *ftpFS) List(ctx context.Context, p string) ([]Entry, error) { return f.list(ctx, p) }

func (f *ftpFS) list(_ context.Context, p string) ([]Entry, error) {
	if p == "" {
		p = "/"
	}
	f.listing = true
	raw, err := f.c.List(p)
	f.listing = false
	if err != nil {
		return nil, ftpError(Target{}, p, err)
	}
	out := make([]Entry, 0, len(raw))
	for _, e := range raw {
		if e.Name == "." || e.Name == ".." {
			continue
		}
		out = append(out, Entry{
			Name: e.Name,
			Size: clampSize(e.Size),
			Dir:  e.Type == ftp.EntryTypeFolder,
		})
	}
	return out, nil
}

// Open starts a RETR at offset, which the library turns into REST + RETR. The
// library requires REST's 350 reply before sending RETR, so a server without
// restarts fails here instead of streaming from byte zero.
//
// The transfer type is set to binary first: FTP's default ASCII mode rewrites
// line endings, corrupting files and shifting resume offsets.
func (f *ftpFS) Open(_ context.Context, p string, offset int64) (io.ReadCloser, error) {
	if err := f.c.Type(ftp.TransferTypeBinary); err != nil {
		return nil, ftpError(Target{}, p, err)
	}
	var (
		resp *ftp.Response
		err  error
	)
	if offset > 0 {
		resp, err = f.c.RetrFrom(p, uint64(offset))
	} else {
		resp, err = f.c.Retr(p)
	}
	if err != nil {
		return nil, ftpError(Target{}, p, err)
	}
	f.open = resp
	return resp, nil
}

// ftpError translates RFC 959 reply codes into this package's errors: 530 and
// 332 are authentication, 550 is a missing path. The transient 450 and 451
// stay unmapped, since a busy server says nothing about the file being gone.
func ftpError(t Target, p string, err error) error {
	where := p
	if t.Host != "" {
		where = t.Host + p
	}
	var pe *textproto.Error
	if errors.As(err, &pe) {
		msg := pe.Msg[:min(len(pe.Msg), maxReply)]
		switch pe.Code {
		case 530, 332:
			return fmt.Errorf("remotefs: ftp %s: %w (%s)", where, ErrAuth, msg)
		case 550:
			return fmt.Errorf("remotefs: ftp %s: %w (%s)", where, ErrNotFound, msg)
		}
		return fmt.Errorf("remotefs: ftp %s: %d %s", where, pe.Code, msg)
	}
	// The library hands the answer to USER on as a plain text.
	if msg := err.Error(); len(msg) > maxReply {
		return fmt.Errorf("remotefs: ftp %s: %s", where, msg[:maxReply])
	}
	return fmt.Errorf("remotefs: ftp %s: %w", where, err)
}

// clampSize converts the library's uint64 size, treating anything that would
// overflow int64 as a malformed listing and unknown.
func clampSize(n uint64) int64 {
	const max = int64(^uint64(0) >> 1)
	if n > uint64(max) {
		return 0
	}
	return int64(n)
}
