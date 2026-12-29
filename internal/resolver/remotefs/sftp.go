package remotefs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// sftpTimeout bounds the TCP dial and the SSH handshake, never the transfer
// that follows.
const sftpTimeout = 30 * time.Second

// sftpAnswer is how long one look at a file or folder may take.
const sftpAnswer = 2 * time.Minute

// sftpFS is one authenticated SSH connection with the SFTP subsystem open on
// it. Both handles are kept because closing only the SFTP client leaves the
// SSH connection and its goroutines alive for the life of the process.
type sftpFS struct {
	ssh *ssh.Client
	c   *sftp.Client
}

func (d Dialer) dialSFTP(ctx context.Context, t Target, login Login) (FS, error) {
	if login.Username == "" {
		// SFTP has no anonymous mode; this says "add an account" rather than
		// suggesting a wrong password.
		return nil, fmt.Errorf("remotefs: sftp %s: %w", t.Host, ErrNoAccount)
	}
	cb, err := d.hostKeys(t, login)
	if err != nil {
		return nil, err
	}
	conn, err := d.connect(ctx, t.Addr(), sftpTimeout)
	if err != nil {
		return nil, DialError("sftp", t.Addr(), err)
	}
	// The deadline bounds the handshake and is cleared once the session is
	// open, so it does not cut off the transfer.
	_ = conn.SetDeadline(time.Now().Add(sftpTimeout))
	cfg := &ssh.ClientConfig{
		User:            login.Username,
		Auth:            []ssh.AuthMethod{ssh.Password(login.Password)},
		HostKeyCallback: cb,
		Timeout:         sftpTimeout,
	}
	sc, chans, reqs, err := ssh.NewClientConn(conn, t.Addr(), cfg)
	if err != nil {
		_ = conn.Close()
		return nil, sftpDialError(t, err)
	}
	client := ssh.NewClient(sc, chans, reqs)
	fs, err := sftp.NewClient(client)
	if err != nil {
		_ = client.Close()
		// The login worked but the server has no SFTP subsystem enabled.
		return nil, fmt.Errorf("remotefs: sftp %s: the server accepted the login but would not open an SFTP session: %w", t.Host, err)
	}
	_ = conn.SetDeadline(time.Time{})
	return &sftpFS{ssh: client, c: fs}, nil
}

func (f *sftpFS) Close() error {
	err := f.c.Close()
	if cerr := f.ssh.Close(); err == nil {
		err = cerr
	}
	return err
}

// patience closes the connection when an answer takes longer than sftpAnswer,
// which pkg/sftp waits for without end. The caller stops it.
func (f *sftpFS) patience() *time.Timer {
	return time.AfterFunc(sftpAnswer, func() { _ = f.ssh.Close() })
}

func (f *sftpFS) Stat(_ context.Context, p string) (Entry, error) {
	defer f.patience().Stop()
	fi, err := f.c.Stat(p)
	if err != nil {
		return Entry{}, sftpError(p, err)
	}
	return Entry{Name: filepath.ToSlash(fi.Name()), Size: fi.Size(), Dir: fi.IsDir()}, nil
}

func (f *sftpFS) List(_ context.Context, p string) ([]Entry, error) {
	defer f.patience().Stop()
	fis, err := f.c.ReadDir(p)
	if err != nil {
		return nil, sftpError(p, err)
	}
	out := make([]Entry, 0, len(fis))
	for _, fi := range fis {
		out = append(out, Entry{Name: fi.Name(), Size: fi.Size(), Dir: fi.IsDir()})
	}
	return out, nil
}

// Open seeks to offset before handing the file back. SFTP reads are addressed
// by offset, so resuming is exact. A seek past the end yields EOF at once,
// which Backend.transfer reports as a short transfer.
func (f *sftpFS) Open(_ context.Context, p string, offset int64) (io.ReadCloser, error) {
	defer f.patience().Stop()
	file, err := f.c.Open(p)
	if err != nil {
		return nil, sftpError(p, err)
	}
	if offset > 0 {
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			_ = file.Close()
			return nil, sftpError(p, err)
		}
	}
	return file, nil
}

// sftpError maps the os errors pkg/sftp makes of SSH_FX_NO_SUCH_FILE and
// SSH_FX_PERMISSION_DENIED into this package's errors. Permission denied
// stays separate from ErrNotFound: one means the path is wrong, the other the
// account.
func sftpError(p string, err error) error {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("remotefs: sftp %s: %w", p, ErrNotFound)
	case errors.Is(err, os.ErrPermission):
		return fmt.Errorf("remotefs: sftp %s: the account is not allowed to read this path", p)
	}
	return fmt.Errorf("remotefs: sftp %s: %w", p, err)
}

// sftpDialError separates a refused credential from other handshake failures.
// x/crypto/ssh has no typed error for it, so the library's own "unable to
// authenticate" text is matched. Anything else stays a plain error, since a
// misread network failure would bench the account as a bad password.
func sftpDialError(t Target, err error) error {
	if msg := err.Error(); strings.Contains(msg, "unable to authenticate") {
		return fmt.Errorf("remotefs: sftp %s: %w", t.Host, ErrAuth)
	}
	return DialError("sftp", t.Addr(), err)
}
