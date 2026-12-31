package app

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/resolver/remotefs"
)

// OwnServer is the service of an own server that a stored login is for.
type OwnServer struct {
	Host string `json:"host"`
	// Protocol and Port are empty for a login that names the host alone and
	// has not brought a download yet.
	Protocol string `json:"protocol,omitempty"`
	Port     int    `json:"port,omitempty"`
	// KeyKnown says that an SSH key of the server is remembered.
	KeyKnown bool `json:"keyKnown"`
}

// ErrBadAccount is an account id its service cannot use.
var ErrBadAccount = errors.New("accounts: not a usable account")

// accountID is the id an account is stored under. A login to an own server
// that comes with its protocol has one spelling.
func accountID(service, account string) (string, error) {
	if service != remotefs.ResolverID || !strings.Contains(account, "://") {
		return account, nil
	}
	host, s, err := remotefs.ParseAccount(account)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrBadAccount, err)
	}
	return s.Account(host), nil
}

// serviceOf is the host and the service the stored login of account is for. An
// account that names the host alone is tied by its credential, if at all.
func serviceOf(account string, cred accounts.Credential) (string, remotefs.Service, error) {
	host, s, err := remotefs.ParseAccount(account)
	if err == nil && s == (remotefs.Service{}) && cred.Protocol != "" {
		s = remotefs.Service{Protocol: cred.Protocol, Port: cred.Port}
	}
	return host, s, err
}

func (a *App) ownServer(account string) *OwnServer {
	cred, err := a.Accounts.GetCredential(remotefs.ResolverID, account)
	if err != nil {
		return nil
	}
	host, s, err := serviceOf(account, cred)
	if err != nil {
		return nil
	}
	return &OwnServer{Host: host, Protocol: s.Protocol, Port: s.Port, KeyKnown: a.serverDialer().RemembersKey(host, s)}
}

// ForgetServerKey drops the SSH key remembered for the server of a stored
// login, for a server that was rebuilt.
func (a *App) ForgetServerKey(account string) error {
	account, err := accountID(remotefs.ResolverID, account)
	if err != nil {
		return err
	}
	cred, err := a.Accounts.GetCredential(remotefs.ResolverID, account)
	if err != nil {
		return err
	}
	if cred.IsZero() {
		return fmt.Errorf("%w: no login is stored for %s", ErrBadAccount, account)
	}
	host, s, err := serviceOf(account, cred)
	if err != nil {
		return err
	}
	return a.serverDialer().ForgetKey(host, s)
}

func (a *App) serverDialer() remotefs.Dialer {
	return remotefs.Dialer{KnownHostsFile: a.knownHostsPath(), Net: a.dialHoster}
}

// wireOwnServers hands the stored logins to the resolver and the backend.
func (a *App) wireOwnServers(eng remotefs.Downloader) {
	logins, dialer := a.serverLogins(), a.serverDialer()
	a.Registry.Register(remotefs.Resolver{Accounts: logins, Dialer: dialer})
	a.remotefsBackend(eng).SetLogins(logins, dialer)
}

// serverLogins returns the snapshot of the logins to the user's own servers.
// Disabled accounts are skipped, which also stops their https:// links being
// claimed.
func (a *App) serverLogins() remotefs.Logins {
	out := remotefs.Logins{}
	for _, id := range a.Accounts.AccountIDs(remotefs.ResolverID) {
		if !a.accountEnabled(remotefs.ResolverID, id) {
			continue
		}
		cred, err := a.Accounts.GetCredential(remotefs.ResolverID, id)
		if err != nil || cred.IsZero() {
			continue
		}
		host, s, err := serviceOf(id, cred)
		if err != nil {
			continue
		}
		key := s.Account(host)
		// The login entered for exactly this service wins over one that was
		// tied to it later.
		if _, taken := out[key]; taken && id != key {
			continue
		}
		out[key] = remotefs.Login{Username: cred.Username, Password: cred.Password}
	}
	return out
}

// tieServerLogin ties the login that fetched link to the service link is on,
// where the account names the host alone. From then on no other service of
// that host is sent the password.
func (a *App) tieServerLogin(link string) {
	t, err := remotefs.Parse(link, true)
	if err != nil {
		return
	}
	a.rewireMu.Lock()
	defer a.rewireMu.Unlock()
	if login, ok := a.serverLogins().Login(t); !ok || login.For != (remotefs.Service{}) {
		return
	}
	s := t.Service()
	for _, id := range a.Accounts.AccountIDs(remotefs.ResolverID) {
		if !strings.EqualFold(strings.TrimSpace(id), t.Host) {
			continue
		}
		if err := a.Accounts.ChangeCredential(remotefs.ResolverID, id, func(c accounts.Credential) accounts.Credential {
			if c.Protocol == "" {
				c.Protocol, c.Port = s.Protocol, s.Port
			}
			return c
		}); err != nil {
			log.Printf("the login for %s stays open to every service of the server: %v", t.Host, err)
		}
	}
	a.wireOwnServers(engineHandoff{a.Engine, a})
}

// knownHostsPath is where accepted SSH host keys are kept, beside
// accounts.json. It is not ~/.ssh/known_hosts: the container user has no
// useful home, and the app should not edit a person's ssh configuration.
func (a *App) knownHostsPath() string {
	return filepath.Join(filepath.Dir(a.dlDir), "known_hosts")
}
