package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/relay"

	"github.com/junkerderprovinz/knightloader/internal/apitoken"
)

// requestOn sends method path to the test server with Host set to host and,
// when origin is set, the Origin a page on that name would send.
func requestOn(t *testing.T, url, method, path, host, origin string, header map[string]string) int {
	t.Helper()
	req, err := http.NewRequest(method, url+path, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// TestAnInstanceWithoutAPasswordAnswersOnEveryName: a reverse proxy or a
// dynamic DNS name nobody listed yet reaches the whole app.
func TestAnInstanceWithoutAPasswordAnswersOnEveryName(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()

	for _, host := range []string{
		"192.168.1.20:8749",
		"tower:8749",
		"kl.dyndns.example",
		"kl.example.com:443",
	} {
		if code := requestOn(t, srv.URL, http.MethodGet, "/api/tasks", host, "", nil); code != http.StatusOK {
			t.Errorf("GET /api/tasks on %s answered %d, want 200", host, code)
		}
		if code := requestOn(t, srv.URL, http.MethodGet, "/", host, "", nil); code != http.StatusOK {
			t.Errorf("GET / on %s answered %d, want 200", host, code)
		}
	}
}

// TestTheRelayKnowsTheInstancesOwnNames: a relay hello proves an id only to
// the relay it names, so the relay takes the names nobody outside the local
// network can point here, and the domains the owner listed.
func TestTheRelayKnowsTheInstancesOwnNames(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	cfg := a.Settings.Get()
	cfg.KnownDomains = []string{"https://kl.example.com/kl", "plain.example.org"}
	cfg.RelayURL = "wss://relay.example.net"
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}

	for _, host := range []string{
		"",
		"192.168.1.20:8749",
		"[::1]:8749",
		"localhost:8749",
		// The desktop window on Windows and on Linux.
		"wails.localhost",
		"wails",
		// A machine name, and Sonarr calling the container by its name.
		"tower:8749",
		"knightloader:8749",
		"tower.local:8749",
		"nas.lan",
		"nas.home.arpa",
		"host.docker.internal:8749",
		"KL.Example.COM",
		"kl.example.com.",
		"plain.example.org",
		"relay.example.net",
	} {
		if !ownHost(a, host) {
			t.Errorf("ownHost(%q) = false, want true", host)
		}
	}
	for _, host := range []string{"evil.example:8749", "kl.dyndns.example"} {
		if ownHost(a, host) {
			t.Errorf("ownHost(%q) = true, want false", host)
		}
	}
}

// TestAPasswordLetsEveryNameThrough: with a password the session cookie is
// what keeps a rebound page out, and a reverse proxy on a name nobody listed
// yet still reaches the login.
func TestAPasswordLetsEveryNameThrough(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	setPassword(t, a, "a-good-password")
	if code := requestOn(t, srv.URL, http.MethodGet, "/api/signin/v1/options", "kl.example.com", "", nil); code != http.StatusOK {
		t.Errorf("the sign-in on an unlisted domain answered %d, want 200", code)
	}
	if code := requestOn(t, srv.URL, http.MethodGet, "/api/tasks", "kl.example.com", "", nil); code != http.StatusUnauthorized {
		t.Errorf("GET /api/tasks on an unlisted domain without a session answered %d, want 401", code)
	}
}

// TestATokenPassesOnAnyName: a phone or a script calls the address it was
// given, and a made-up token gets no further than no token at all.
func TestATokenPassesOnAnyName(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	setPassword(t, a, "a-good-password")
	_, secret, err := scopedToken(a, "phone", apitoken.AllScopes())
	if err != nil {
		t.Fatal(err)
	}
	auth := map[string]string{"Authorization": "Bearer " + secret}
	if code := requestOn(t, srv.URL, http.MethodGet, "/api/tasks", "kl.dyndns.example", "", auth); code != http.StatusOK {
		t.Errorf("GET /api/tasks with a token on an unlisted domain answered %d, want 200", code)
	}
	wrong := map[string]string{"Authorization": "Bearer not-a-token"}
	if code := requestOn(t, srv.URL, http.MethodGet, "/api/tasks", "kl.dyndns.example", "", wrong); code != http.StatusUnauthorized {
		t.Errorf("GET /api/tasks with a made-up token on an unlisted domain answered %d, want 401", code)
	}
}

// The Host header of a relay connection comes from whoever opens it, which
// may be another relay passing a member's proof on under its own name, so the
// relay goes only by the names of this machine and the ones the owner set.
func TestTheServedRelayGoesOnlyByThisMachinesNames(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	cfg := a.Settings.Get()
	cfg.KnownDomains = []string{"https://kl.example.com/kl"}
	cfg.RelayURL = "ws://192.168.20.11:8760"
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
	machine, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	names := func(host string) []string {
		r := httptest.NewRequest(http.MethodGet, "/relay/connect", nil)
		r.Host = host
		return relayNames(a, r)
	}

	for _, host := range []string{"127.0.0.1:8749", "[::1]:8749", "localhost:8749", machine + ":8749", "192.168.20.11:8760", "kl.example.com"} {
		if want := relay.RelayHost(host); !slices.Contains(names(host), want) {
			t.Errorf("reached as %s the relay goes by %v, want %s among them", host, names(host), want)
		}
	}
	for _, host := range []string{"203.0.113.9:8749", "otherrelay:8749", "otherrelay.lan", "otherrelay.local:8749"} {
		if got := names(host); slices.Contains(got, relay.RelayHost(host)) {
			t.Errorf("reached as %s the relay goes by %v, which another relay could name", host, got)
		}
	}
}
