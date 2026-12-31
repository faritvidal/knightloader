package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/app"
)

func knownAt(t *testing.T, a *app.App, addresses ...string) {
	t.Helper()
	raw, err := json.Marshal(addresses)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Settings.SetPartial(map[string]json.RawMessage{"knownDomains": raw}); err != nil {
		t.Fatal(err)
	}
}

func followedBy(a *app.App) string {
	g := a.Federation.Group()
	if g == nil {
		return ""
	}
	url, _ := g.Following()
	return url
}

// serveRelay switches the relay of the instance at base on or off, which goes
// on dialling the one at relayURL.
func serveRelay(t *testing.T, base, relayURL string, on bool) {
	t.Helper()
	if code, cfg := putRelayConfig(t, base, fmt.Sprintf(`{"relayUrl":%q,"serve":%t}`, relayURL, on)); code != http.StatusOK {
		t.Fatalf("PUT /api/relay/config = %d %+v", code, cfg)
	}
}

func TestAPairedInstanceUsesTheRelayAnotherOneServes(t *testing.T) {
	t.Parallel()
	srvA, a, _, b, relayURL, _ := joinedTwo(t)
	knownAt(t, a, srvA.URL)

	serveRelay(t, srvA.URL, relayURL, true)
	waitFor(t, "the other instance to dial the served relay", func() bool { return followedBy(b) == srvA.URL+relaySocketPath })

	serveRelay(t, srvA.URL, relayURL, false)
	waitFor(t, "the other instance to hang up on it", func() bool { return followedBy(b) == "" })
}

func TestInAFortressThePairingAloneHearsOfTheServedRelay(t *testing.T) {
	t.Parallel()
	srvA, a, srvB, b, relayURL, _ := joinedTwo(t)
	_, words := newWords(t)
	if code, raw := postJSON(t, http.MethodPost, srvA.URL+"/api/fortress/join", map[string]string{"phrase": words}); code != http.StatusOK {
		t.Fatalf("join answered %d: %s", code, raw)
	}
	waitFor(t, "the paired instance following into the fortress", func() bool { return fortressNow(t, srvB.URL).Joined })
	knownAt(t, a, srvA.URL)

	serveRelay(t, srvA.URL, relayURL, true)
	waitFor(t, "the pairing in the fortress to dial the served relay", func() bool { return followedBy(b) == srvA.URL+relaySocketPath })
	if got := fortressSelf(a).ServedRelay; got != "" {
		t.Errorf("the fortress hears of the relay at %q", got)
	}
}

func TestTheServedRelayIsNamedAtAnAddressThatWorksFromOutside(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	for _, c := range []struct {
		serve         bool
		address, want string
	}{
		{true, "https://kl.example.org", "https://kl.example.org/relay/connect"},
		{true, "https://example.org/kl/", "https://example.org/kl/relay/connect"},
		{true, "", ""},
		{false, "https://kl.example.org", ""},
	} {
		if c.address == "" {
			knownAt(t, a)
		} else {
			knownAt(t, a, c.address)
		}
		serveRelay(t, srv.URL, "", c.serve)
		if got := servedRelay(a); got != c.want {
			t.Errorf("serving %t at %q names %q, want %q", c.serve, c.address, got, c.want)
		}
	}
}
