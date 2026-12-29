package remotefs

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/junkerderprovinz/knightloader/internal/sealed"
)

// knownHostsMu serialises the read-append cycle in hostKeys, so two tasks
// meeting the same new host do not both append it.
var knownHostsMu sync.Mutex

// hostKeys returns a trust-on-first-use host key check: an unknown host's key
// is recorded, and afterwards it must match, as with ssh(1) after answering
// "yes". Accepting any key would allow a machine in the middle, and refusing
// unknown hosts would lock out a headless app that cannot prompt. A machine in
// the middle on the very first connection remains undetected.
//
// Another port of a known host may belong to somebody else on that machine, so
// a new key there needs a login stored for that port.
func (d Dialer) hostKeys(t Target, login Login) (ssh.HostKeyCallback, error) {
	path := d.KnownHostsFile
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("remotefs: sftp: no known-hosts file is configured and this machine has no home directory: %w", err)
		}
		path = filepath.Join(home, ".ssh", "known_hosts")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("remotefs: sftp: %w", err)
	}
	return func(hostport string, remote net.Addr, key ssh.PublicKey) error {
		knownHostsMu.Lock()
		defer knownHostsMu.Unlock()
		// Read again on every dial, so a line removed by hand takes effect
		// without a restart.
		accepted, err := sealed.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remotefs: sftp: %w", err)
		}
		verify, err := knownKeys(accepted)
		if err != nil {
			return fmt.Errorf("remotefs: sftp: %s is unreadable: %w", path, err)
		}
		err = verify(hostport, remote, key)
		if err == nil {
			return nil
		}
		var ke *knownhosts.KeyError
		if !errors.As(err, &ke) || len(ke.Want) > 0 {
			// A known host offered a different key: a rebuilt server or a
			// machine in the middle, which cannot be told apart.
			return fmt.Errorf("remotefs: sftp %s: the server's host key changed since it was first accepted; "+
				"if the server really was rebuilt, choose Forget SSH key at its entry under Accounts: %w", hostport, err)
		}
		if login.For == (Service{}) && !acceptedElsewhere(accepted, t.Host, key) {
			return fmt.Errorf("remotefs: sftp %s: %w", hostport, ErrOtherPort)
		}
		// The format is what ssh(1) reads, with the address normalised
		// ("[host]:port" for a non-standard port).
		if len(accepted) > 0 && !bytes.HasSuffix(accepted, []byte("\n")) {
			accepted = append(accepted, '\n')
		}
		line := knownhosts.Line([]string{knownhosts.Normalize(hostport)}, key)
		if err := sealed.Replace(path, append(accepted, line+"\n"...), 0o600); err != nil {
			return fmt.Errorf("remotefs: sftp: %w", err)
		}
		return nil
	}, nil
}

// knownKeys reads the content of a known-hosts file. The knownhosts package
// takes files alone, so a copy lies in the temporary folder while it reads.
func knownKeys(content []byte) (ssh.HostKeyCallback, error) {
	f, err := os.CreateTemp("", "kl-known-hosts-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(content)
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	return knownhosts.New(f.Name())
}

// ErrOtherPort is an unknown host key on a server whose key is remembered from
// another port.
var ErrOtherPort = errors.New("the server shows another SSH key here than on the port KnightLoader knows; if this port is yours too, add a login for it under Accounts")

// acceptedElsewhere reports whether key may be the first one of a new port of
// host: nothing is remembered for host, or this very key is.
func acceptedElsewhere(known []byte, host string, key ssh.PublicKey) bool {
	seen := false
	for line := range strings.Lines(string(known)) {
		if !slices.ContainsFunc(lineAddresses(line), func(a string) bool { return hostOf(a) == host }) {
			continue
		}
		seen = true
		if _, _, same, _, _, err := ssh.ParseKnownHosts([]byte(line)); err == nil && bytes.Equal(same.Marshal(), key.Marshal()) {
			return true
		}
	}
	return !seen
}

// lineAddresses are the addresses a line of a known-hosts file is about.
func lineAddresses(line string) []string {
	fields := strings.Fields(line)
	if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
		return nil
	}
	return strings.Split(fields[0], ",")
}

// hostOf is the host of an address in a known-hosts file, which reads
// "[host]:port" away from the standard port.
func hostOf(address string) string {
	if host, _, err := net.SplitHostPort(address); err == nil {
		return host
	}
	return address
}

// covers reports whether the remembered address is one s of host uses, any
// port of it for a login filed under the host alone.
func covers(address, host string, s Service) bool {
	if s == (Service{}) {
		return hostOf(address) == host
	}
	return s.Protocol == "sftp" && address == knownhosts.Normalize(net.JoinHostPort(host, strconv.Itoa(s.Port)))
}

// RemembersKey reports whether an SSH key is remembered for the service s of
// host.
func (d Dialer) RemembersKey(host string, s Service) bool {
	knownHostsMu.Lock()
	defer knownHostsMu.Unlock()
	known, err := sealed.ReadFile(d.KnownHostsFile)
	if err != nil {
		return false
	}
	for line := range strings.Lines(string(known)) {
		if slices.ContainsFunc(lineAddresses(line), func(a string) bool { return covers(a, host, s) }) {
			return true
		}
	}
	return false
}

// ForgetKey drops the SSH key remembered for the service s of host, so the
// next connection accepts the one the server shows then.
func (d Dialer) ForgetKey(host string, s Service) error {
	knownHostsMu.Lock()
	defer knownHostsMu.Unlock()
	known, err := sealed.ReadFile(d.KnownHostsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("remotefs: %w", err)
	}
	var kept strings.Builder
	for line := range strings.Lines(string(known)) {
		addresses := lineAddresses(line)
		rest := slices.DeleteFunc(slices.Clone(addresses), func(a string) bool { return covers(a, host, s) })
		switch {
		case len(rest) == len(addresses):
			kept.WriteString(line)
		case len(rest) > 0:
			kept.WriteString(strings.Replace(line, strings.Join(addresses, ","), strings.Join(rest, ","), 1))
		}
	}
	if err := sealed.Replace(d.KnownHostsFile, []byte(kept.String()), 0o600); err != nil {
		return fmt.Errorf("remotefs: %w", err)
	}
	return nil
}
