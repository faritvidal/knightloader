package remotefs

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh/knownhosts"
)

func TestALoginGoesOnlyToTheServiceItWasStoredFor(t *testing.T) {
	logins := Logins{
		"sftp://box.example.net:22":       {Username: "sftp"},
		"ftps://box.example.net:21":       {Username: "ftps"},
		"ftp://nas.lan:2121":              {Username: "ftp"},
		"webdavs://cloud.example.com:443": {Username: "dav"},
		"webdav://nas.lan:8080":           {Username: "plain dav"},
		"sftp://[fd00::1]:22":             {Username: "six"},
		"old.example.net":                 {Username: "old"},
	}
	for link, want := range map[string]string{
		"sftp://box.example.net/x":         "sftp",
		"sftp://Box.Example.net:22/x":      "sftp",
		"sftp://box.example.net:2222/x":    "",
		"ftps://box.example.net/x":         "ftps",
		"ftp://box.example.net/x":          "ftps",
		"ftp://box.example.net:2121/x":     "",
		"ftps://nas.lan:2121/x":            "ftp",
		"webdavs://box.example.net/x":      "",
		"https://cloud.example.com/x":      "dav",
		"webdavs://cloud.example.com/x":    "dav",
		"https://cloud.example.com:8443/x": "",
		"webdav://cloud.example.com:443/x": "",
		"webdavs://nas.lan:8080/x":         "plain dav",
		"sftp://[fd00::1]/x":               "six",
		"sftp://old.example.net:2222/x":    "old",
		"https://old.example.net/x":        "old",
	} {
		target, err := Parse(link, true)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := logins.Login(target); got.Username != want {
			t.Errorf("%s gets the login %q, want %q", link, got.Username, want)
		}
	}
	if (Resolver{Accounts: logins}).Match("https://box.example.net/film.mkv") {
		t.Error("a web link is taken for WebDAV on a server whose login is for SFTP")
	}
}

func TestAnAccountIDNamesTheServiceOfAServer(t *testing.T) {
	for id, want := range map[string]string{
		"NAS.lan":                         "nas.lan",
		"sftp://nas.lan":                  "sftp://nas.lan:22",
		"SFTP://Nas.lan:2222/volume1/":    "sftp://nas.lan:2222",
		"webdavs://cloud.example.com/dav": "webdavs://cloud.example.com:443",
		"ftps://[fd00::1]:990":            "ftps://[fd00::1]:990",
	} {
		host, service, err := ParseAccount(id)
		if err != nil {
			t.Errorf("ParseAccount(%q): %v", id, err)
		} else if got := service.Account(host); got != want {
			t.Errorf("%q reads as %q, want %q", id, got, want)
		}
	}
	for _, id := range []string{"gopher://nas.lan", "sftp://", "sftp://nas.lan:0", "sftp://nas.lan:99999"} {
		if _, _, err := ParseAccount(id); err == nil {
			t.Errorf("%q was read as a server", id)
		}
	}
}

func TestALoginForAnotherServiceIsSaidToBeOne(t *testing.T) {
	logins := Logins{"ftp://nas.lan:21": {Username: "alice", Password: "secret"}}
	nas, _ := Parse("sftp://nas.lan/x", false)
	if _, _, err := connect(t.Context(), Dialer{}, logins, nas); !errors.Is(err, ErrOtherService) {
		t.Errorf("sftp: %v, want ErrOtherService", err)
	}

	s := newFakeFTP(t, "alice", "secret", ftpTree())
	logins = Logins{"sftp://" + net.JoinHostPort(s.host(), "22"): {Username: "alice", Password: "secret"}}
	if _, _, err := connect(t.Context(), Dialer{}, logins, s.target("/")); !errors.Is(err, ErrAuth) || !errors.Is(err, ErrOtherService) {
		t.Errorf("ftp: %v, want the refusal and that the login is for another service", err)
	}
}

func TestALoginForFTPSNeverCrossesInTheClear(t *testing.T) {
	said := make(chan string, 16)
	target := ftpServer(t, func(cmd string) string {
		said <- cmd
		return "502 not here\r\n"
	})
	account := Service{"ftps", target.Port}.Account(target.Host)
	_, _, err := connect(t.Context(), Dialer{}, Logins{account: {Username: "alice", Password: "secret"}}, target)
	if !errors.Is(err, ErrEncryptedLogin) {
		t.Errorf("error = %v, want ErrEncryptedLogin", err)
	}
	for len(said) > 0 {
		if cmd := <-said; cmd == "USER" || cmd == "PASS" {
			t.Errorf("the client sent %s without encryption", cmd)
		}
	}
}

func TestANewKeyOnAnotherPortOfAKnownServerNeedsALoginForThatPort(t *testing.T) {
	s := newFakeSFTP(t, "alice", "secret", ftpTree())
	target := s.target("/")
	d := dialerFor(t)
	known := knownhosts.Line([]string{target.Host}, testSigner(t).PublicKey()) + "\n"
	if err := os.WriteFile(d.KnownHostsFile, []byte(known), 0o600); err != nil {
		t.Fatal(err)
	}
	login := Login{Username: "alice", Password: "secret"}

	if _, _, err := connect(t.Context(), d, Logins{target.Host: login}, target); !errors.Is(err, ErrOtherPort) {
		t.Errorf("a login of the whole server: %v, want ErrOtherPort", err)
	}
	if now, _ := os.ReadFile(d.KnownHostsFile); string(now) != known {
		t.Errorf("the refused key was remembered:\n%s", now)
	}
	_, fs, err := connect(t.Context(), d, Logins{target.Service().Account(target.Host): login}, target)
	if err != nil {
		t.Fatalf("a login for this port: %v", err)
	}
	_ = fs.Close()
}

func TestAServerThatMovedToAnotherPortKeepsItsKey(t *testing.T) {
	s := newFakeSFTP(t, "alice", "secret", ftpTree())
	target := s.target("/")
	d := dialerFor(t)
	if err := os.WriteFile(d.KnownHostsFile, []byte(knownhosts.Line([]string{target.Host}, s.pub)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, fs, err := connect(t.Context(), d, Logins{target.Host: {Username: "alice", Password: "secret"}}, target)
	if err != nil {
		t.Fatal(err)
	}
	_ = fs.Close()
}

func TestForgettingTheKeyOfAServerLeavesTheOthers(t *testing.T) {
	d := Dialer{KnownHostsFile: filepath.Join(t.TempDir(), "known_hosts")}
	key := testSigner(t).PublicKey()
	sftp := Service{"sftp", 22}
	if d.RemembersKey("nas.lan", Service{}) {
		t.Error("a key is remembered before there is a file")
	}
	if err := d.ForgetKey("nas.lan", Service{}); err != nil {
		t.Errorf("nothing to forget: %v", err)
	}
	file := strings.Join([]string{
		"# servers",
		knownhosts.Line([]string{"nas.lan", "box.example.net"}, key),
		knownhosts.Line([]string{"[nas.lan]:2222"}, key),
		knownhosts.Line([]string{"other-nas.lan"}, key),
	}, "\n") + "\n"
	if err := os.WriteFile(d.KnownHostsFile, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	if !d.RemembersKey("nas.lan", sftp) || !d.RemembersKey("nas.lan", Service{}) || d.RemembersKey("nas.lan", Service{"ftp", 22}) {
		t.Error("the remembered key is not found for its service alone")
	}

	if err := d.ForgetKey("nas.lan", sftp); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		host string
		s    Service
		want bool
	}{
		{"nas.lan", sftp, false},
		{"nas.lan", Service{"sftp", 2222}, true},
		{"box.example.net", sftp, true},
		{"other-nas.lan", sftp, true},
	} {
		if got := d.RemembersKey(c.host, c.s); got != c.want {
			t.Errorf("key of %s: remembered %v, want %v", c.s.Account(c.host), got, c.want)
		}
	}

	if err := d.ForgetKey("nas.lan", Service{}); err != nil {
		t.Fatal(err)
	}
	if d.RemembersKey("nas.lan", Service{}) || !d.RemembersKey("other-nas.lan", Service{}) {
		t.Error("the whole server is not forgotten, or another one is")
	}
}
