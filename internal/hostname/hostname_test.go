package hostname

import (
	"strings"
	"testing"
)

func TestNamesOutsidersCannotOwnAreHomeNames(t *testing.T) {
	for _, host := range []string{
		"127.0.0.1:8749", "192.168.1.5", "10.0.0.7:8749", "100.64.1.2:8749", "203.0.113.9:8749",
		"[::1]:8749", "[::1]", "[fd00::5]:8749", "[fe80::1%25eth0]:8749", "[fe80::1%eth0]", "[2001:db8::1]:443",
		"localhost", "localhost:8749", "LOCALHOST", "localhost.", "wails.localhost",
		"tower", "tower:8749", "Tower.", "xn--mnchen-3ya",
		"tower.local", "TOWER.LOCAL:8749", "nas.lan", "nas.home", "nas.home.arpa", "box.internal",
		"tower.localdomain", "nas.fritz.box", "a.b.local", "tower.tail1234.ts.net.", "my_nas.lan",
	} {
		name, ok := Of(host)
		if !ok || !AtHome(name) {
			t.Errorf("%q reads as %q, %v and is not a home name", host, name, ok)
		}
	}
}

func TestNamesOutsidersCanOwnAreNot(t *testing.T) {
	for _, host := range []string{
		"attacker.example", "attacker.example:8749", "files.example.com.", "192.168.1.5.attacker.example",
		"127.0.0.1.nip.io:8749", "local.attacker.example", "tower.local.attacker.example", "tower.evillocal",
		"evillan.com", "fritz.box", "fritz.box.example", "nas.xfritz.box", "ts.net", "ts.net.example", "nas.xts.net",
		"home.arpa.example", "tower.locals", "nas.myfritz.net", "xn--mnchen-3ya.de", "tower.box",
		// Only a program sends these spellings, since a browser writes an address out.
		"127.1", "0x7f.0.0.1", "010.0.0.1",
	} {
		name, ok := Of(host)
		if !ok || AtHome(name) {
			t.Errorf("%q reads as %q, %v and passes for a home name", host, name, ok)
		}
	}
}

func TestAHostNoBrowserSendsIsNoName(t *testing.T) {
	for _, host := range []string{
		"", ".", "..", ".local", "..local", "tower..local", "tower.local..", ":8749", "[]", "[]:8749",
		"attacker.example:80:tower", "attacker.example:1:.local",
		"user@192.168.1.5", "user@tower", "tower@attacker.example", "attacker.example/.local", "attacker.example#.local",
		"attacker.example,tower.local", "attacker.example tower", "[attacker.example]", "[tower]", "[127.0.0.1]:80", "::1",
		"m\u00fcnchen.local", "tower.local\u3002", "a%2eb.local", strings.Repeat("a", 64) + ".local",
		strings.Repeat("a.", 127) + "local",
	} {
		if name, ok := Of(host); ok {
			t.Errorf("%q reads as the name %q", host, name)
		}
	}
}

func TestANameSomebodyTypesIsCleaned(t *testing.T) {
	for typed, want := range map[string]string{
		"files.example.com":                    "files.example.com",
		"  Files.Example.COM. ":                "files.example.com",
		"files.example.com:8443":               "files.example.com",
		"https://files.example.com/settings?x": "files.example.com",
		"HTTPS://files.example.com:8443":       "files.example.com",
		"m\u00fcnchen.example":                 "xn--mnchen-3ya.example",
		"M\u00dcNCHEN.example":                 "xn--mnchen-3ya.example",
		"xn--mnchen-3ya.example":               "xn--mnchen-3ya.example",
		"my_app.example.com":                   "my_app.example.com",
		"[::1]:8749":                           "::1",
	} {
		got, err := Clean(typed)
		if err != nil || got != want {
			t.Errorf("Clean(%q) = %q, %v, want %q", typed, got, err, want)
		}
	}
	for _, typed := range []string{"", "  ", ".", "*.example.com", ".example.com", "files example.com", "https://", "https://user@files.example.com", "a/b", "files..example.com"} {
		if got, err := Clean(typed); err == nil {
			t.Errorf("Clean(%q) = %q, want an error", typed, got)
		}
	}
}
