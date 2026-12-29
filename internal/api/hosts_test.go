package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/relay"

	"github.com/junkerderprovinz/knightloader/internal/apitoken"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/settings"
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

const strangeName = "kl.attacker.example"

func hostsOf(t *testing.T, base string) hostsAnswer {
	t.Helper()
	var v hostsAnswer
	code, _, body := sendJSON(t, http.DefaultClient, http.MethodGet, base+"/api/hosts", nil)
	if err := json.Unmarshal(body, &v); code != http.StatusOK || err != nil {
		t.Fatalf("the host names = %d %s", code, body)
	}
	return v
}

func TestWithoutAPasswordAnUnknownNameGetsNothingFromTheAPI(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()

	for _, r := range [][2]string{
		{http.MethodGet, "/api/tasks"},
		{http.MethodGet, "/api/settings"},
		{http.MethodPatch, "/api/settings"},
		{http.MethodPost, "/api/links"},
		{http.MethodGet, "/api/ws"},
		{http.MethodPost, "/api/hosts"},
		{http.MethodPut, "/api/signin/v1/me/password"},
		{http.MethodGet, "/api/signin/v1/options"},
		{http.MethodGet, "/api/tasks/x/file?ticket=1.2.3"},
	} {
		if code := requestOn(t, srv.URL, r[0], r[1], strangeName+":8749", "http://"+strangeName+":8749", nil); code != http.StatusForbidden {
			t.Errorf("%s %s under an unknown name answered %d, want 403", r[0], r[1], code)
		}
	}
	for _, h := range [][2]string{{"Authorization", "Bearer guess"}, {"X-Forwarded-Host", "tower"}, {"X-Forwarded-Prefix", "/remote/"}} {
		if code := requestOn(t, srv.URL, http.MethodGet, "/api/tasks", strangeName, "", map[string]string{h[0]: h[1]}); code != http.StatusForbidden {
			t.Errorf("with %s: %s an unknown name answered %d, want 403", h[0], h[1], code)
		}
	}
	if closed(a) {
		t.Error("a request under an unknown name set the first password")
	}
	for path, want := range map[string]int{"/": http.StatusOK, "/api/health": http.StatusOK, "/api/group/call": http.StatusNotFound} {
		method := http.MethodGet
		if want == http.StatusNotFound {
			method = http.MethodPost
		}
		if code := requestOn(t, srv.URL, method, path, strangeName, "", map[string]string{"Content-Type": "application/x-kit-upload"}); code != want {
			t.Errorf("%s under an unknown name answered %d, want %d", path, code, want)
		}
	}
	if v := hostsOf(t, srv.URL); !v.Asks || !slices.Equal(v.Waiting, []string{strangeName}) {
		t.Errorf("the host names = %+v, want the refused one waiting", v)
	}
}

func TestWithoutAPasswordHomeNamesNeverAsk(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()
	for _, host := range []string{
		"192.168.1.20:8749", "[::1]:8749", "localhost:8749", "tower:8749", "wails.localhost", "wails",
		"tower.local", "nas.fritz.box", "tower.tail1234.ts.net", "host.docker.internal:8749",
	} {
		if code := requestOn(t, srv.URL, http.MethodGet, "/api/tasks", host, "", nil); code != http.StatusOK {
			t.Errorf("GET /api/tasks on %s answered %d, want 200", host, code)
		}
	}
	if v := hostsOf(t, srv.URL); len(v.Waiting) != 0 {
		t.Errorf("waiting = %v after requests under home names", v.Waiting)
	}
}

func TestAnAllowedNameOpensAtOnceUntilItIsRemoved(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	const name = "files.example.com"
	get := func(host string) int { return requestOn(t, srv.URL, http.MethodGet, "/api/tasks", host, "", nil) }

	get(strangeName)
	get(name)
	if v := hostsOf(t, srv.URL); !slices.Equal(v.Waiting, []string{name, strangeName}) {
		t.Fatalf("waiting = %v, want the newest first", v.Waiting)
	}
	if code, _, body := sendJSON(t, http.DefaultClient, http.MethodPost, srv.URL+"/api/hosts", map[string]string{"host": "https://Files.Example.com/"}); code != http.StatusOK {
		t.Fatalf("allowing the name = %d %s", code, body)
	}
	if v := hostsOf(t, srv.URL); !slices.Equal(v.Allowed, []string{name}) || !slices.Equal(v.Waiting, []string{strangeName}) {
		t.Fatalf("the host names = %+v", v)
	}
	if code := get("FILES.example.com.:443"); code != http.StatusOK {
		t.Errorf("the allowed name answered %d", code)
	}
	for _, host := range []string{"example.com", "x." + name, name + "." + strangeName} {
		if code := get(host); code != http.StatusForbidden {
			t.Errorf("%s answered %d, though only %s is allowed", host, code, name)
		}
	}
	if got := a.Settings.Get().AllowedHosts; !slices.Equal(got, []string{name}) {
		t.Errorf("the settings keep %v", got)
	}
	if code, _, body := sendJSON(t, http.DefaultClient, http.MethodDelete, srv.URL+"/api/hosts/"+name, nil); code != http.StatusOK {
		t.Fatalf("removing the name = %d %s", code, body)
	}
	if code := get(name); code != http.StatusForbidden {
		t.Errorf("a removed name answered %d", code)
	}
}

func TestADismissedNameStaysClosedAndQuiet(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()
	get := func() int { return requestOn(t, srv.URL, http.MethodGet, "/api/tasks", strangeName, "", nil) }
	get()
	if code, _, body := sendJSON(t, http.DefaultClient, http.MethodPost, srv.URL+"/api/hosts/dismiss", map[string]string{"host": strangeName}); code != http.StatusOK {
		t.Fatalf("dismissing = %d %s", code, body)
	}
	if code := get(); code != http.StatusForbidden {
		t.Errorf("a dismissed name answered %d", code)
	}
	if v := hostsOf(t, srv.URL); len(v.Waiting) != 0 {
		t.Errorf("waiting = %v after it was dismissed", v.Waiting)
	}
}

func TestAPageCannotFillTheWaitingNames(t *testing.T) {
	t.Parallel()
	var n hostNotes
	for i := range 200 {
		n.note(fmt.Sprintf("x%d.attacker.example", i))
	}
	if len(n.waiting) != maxWaitingHosts || n.waiting[0] != "x199.attacker.example" {
		t.Errorf("waiting = %v, want the last few", n.waiting)
	}
}

func TestWhatIsNoNameOrWorksAnywayIsNotAllowed(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()
	for host, want := range map[string]string{
		"": "hostNoName", "*.example.com": "hostNoName", "files example.com": "hostNoName",
		"192.168.1.5": "hostWorksAnyway", "tower.local": "hostWorksAnyway", "http://tower:8749/": "hostWorksAnyway",
	} {
		if code, got, _ := sendJSON(t, http.DefaultClient, http.MethodPost, srv.URL+"/api/hosts", map[string]string{"host": host}); code != http.StatusBadRequest || got != want {
			t.Errorf("allowing %q = %d %s, want %s", host, code, got, want)
		}
	}
}

func TestWithTheSignInTurnedOffAnUnknownNameAsksToo(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	signInOff(t, a, "a-good-password")
	if code := requestOn(t, srv.URL, http.MethodGet, "/api/tasks", "tower:8749", "", nil); code != http.StatusOK {
		t.Fatalf("a home name with the sign-in off answered %d", code)
	}
	if code := requestOn(t, srv.URL, http.MethodGet, "/api/tasks", strangeName, "", nil); code != http.StatusForbidden {
		t.Errorf("an unknown name with the sign-in off answered %d, want 403", code)
	}
}

func TestARemovedNameEndsWhatWasOpenUnderIt(t *testing.T) {
	t.Parallel()
	const name = "files.example.com"
	for way, prepare := range map[string]func(*app.App){
		"no password":      func(*app.App) {},
		"sign-in left off": func(a *app.App) { signInOff(t, a, "a-good-password") },
	} {
		srv, a := testServer(t)
		defer srv.Close()
		prepare(a)
		names := func(allowed ...string) {
			t.Helper()
			cfg := a.Settings.Get()
			cfg.AllowedHosts = allowed
			if _, err := a.Settings.Set(cfg); err != nil {
				t.Fatal(err)
			}
		}
		names(name)
		r := guardedRequest(t, a)
		r.Host = name
		if !stillAdmitted(a, r) {
			t.Fatalf("%s: a stream under the allowed name was ended", way)
		}
		names()
		if stillAdmitted(a, r) {
			t.Errorf("%s: a stream under the removed name goes on", way)
		}
	}
}

// Sonarr, an AI client and the drive bring a token whether or not there is a
// password, and get their own answer under any name.
func TestATokenPassesUnderAnyNameWithoutAPassword(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	_, secret, err := scopedToken(a, "script", apitoken.AllScopes())
	if err != nil {
		t.Fatal(err)
	}
	if code := requestOn(t, srv.URL, http.MethodGet, "/api/tasks", strangeName, "", map[string]string{"Authorization": "Bearer " + secret}); code != http.StatusOK {
		t.Errorf("a token under an unknown name answered %d", code)
	}
	cfg := a.Settings.Get()
	cfg.DownloadClientAPI = true
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
	if code := requestOn(t, srv.URL, http.MethodGet, "/api/sabnzbd/api?mode=version&apikey="+secret, strangeName, "", nil); code != http.StatusOK {
		t.Errorf("the SABnzbd door under an unknown name answered %d", code)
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
	cfg.RelayURL, cfg.RelayMode, cfg.RelayServe = "wss://relay.example.net", settings.RelayModeOwn, true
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

func TestTheNameOfSomebodyElsesRelayIsNotThisInstances(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(*settings.Settings){
		"a relay this instance does not serve": func(s *settings.Settings) { s.RelayMode = settings.RelayModeOwn },
		"a relay used before": func(s *settings.Settings) {
			s.RelayMode, s.RelayServe = settings.RelayModeProject, true
		},
	} {
		a := testApp(t)
		cfg := a.Settings.Get()
		cfg.RelayURL = "wss://relay.example.net"
		set(&cfg)
		if _, err := a.Settings.Set(cfg); err != nil {
			t.Fatal(err)
		}
		if ownHost(a, "relay.example.net:8749") {
			t.Errorf("the name of %s counts as this instance's own", name)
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
