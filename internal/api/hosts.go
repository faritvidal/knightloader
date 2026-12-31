package api

// The names this instance answers under. A web page can point its own name at
// an address in the home network, and the browser then takes this instance for
// a part of that page. With a sign-in it gets nowhere, since the session
// belongs to the instance's real name. Without one the name is the only thing
// that gives the page away, so a name an outsider could own waits until
// somebody allows it under one that works.

import (
	"cmp"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"

	kitfortress "github.com/junkerderprovinz/parleyport/kit/fortress"
	"github.com/junkerderprovinz/parleyport/kit/signin"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/hostname"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

const (
	// maxWaitingHosts and maxQuietHosts are how many refused and dismissed
	// names are remembered, since a page can make up as many as it likes.
	maxWaitingHosts = 5
	maxQuietHosts   = 50
)

// hostNotes is what this process remembers about names nobody allowed:
// waiting are the ones refused lately, the newest first, and quiet the ones
// somebody dismissed.
type hostNotes struct {
	mu             sync.Mutex
	waiting, quiet []string
}

// note remembers a refused name for the notice on the overview.
func (n *hostNotes) note(name string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !slices.Contains(n.quiet, name) {
		n.waiting = inFront(n.waiting, name, maxWaitingHosts)
	}
}

func (n *hostNotes) forget(name string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.waiting, n.quiet = without(n.waiting, name), without(n.quiet, name)
}

func (n *hostNotes) dismiss(name string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.waiting, n.quiet = without(n.waiting, name), inFront(n.quiet, name, maxQuietHosts)
}

// inFront puts name before the others and keeps no more than most of them.
func inFront(names []string, name string, most int) []string {
	out := append([]string{name}, without(names, name)...)
	return out[:min(len(out), most)]
}

func without(names []string, name string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == name })
}

// ownHost reports whether a Host header names this instance in a way nobody
// outside the local network can make it resolve to, or somebody here said the
// name is theirs.
func ownHost(a *app.App, host string) bool {
	// A request built in-process, which is how relay calls arrive.
	if host == "" {
		return true
	}
	name, ok := hostname.Of(host)
	if !ok {
		return false
	}
	if hostname.AtHome(name) {
		return true
	}
	if machine, err := os.Hostname(); err == nil && strings.EqualFold(name, strings.TrimSuffix(machine, ".")) {
		return true
	}
	cfg := a.Settings.Get()
	if slices.Contains(cfg.AllowedHosts, name) {
		return true
	}
	names := slices.Clone(cfg.KnownDomains)
	// The address of the group's own relay may be this instance itself while it
	// serves one. Any other relay belongs to somebody else.
	if cfg.RelayServe && cfg.RelayModeOf() == settings.RelayModeOwn {
		names = append(names, cfg.RelayURL)
	}
	return slices.ContainsFunc(names, func(d string) bool { return addressHost(d) == name })
}

// addressHost is the host of an address as the owner typed it, with or
// without a scheme in front, or "" when it has none.
func addressHost(address string) string {
	address = strings.TrimSpace(address)
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	name, _ := hostname.Clean(u.Host)
	return name
}

// knownNames refuses a call to the API that is let in only because nobody has
// to sign in here and that came under a name nobody allowed. The open routes
// ask for a credential of their own or say nothing about this install.
func knownNames(a *app.App, reg *Registry, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, ok := signin.From(r.Context())
		if !ok || !walkedIn(v) || reg.open(r.URL.Path) || ownHost(a, r.Host) || carriesKey(a, r) {
			next.ServeHTTP(w, r)
			return
		}
		name, ok := hostname.Of(r.Host)
		if ok {
			reg.hosts.note(name)
		}
		writeJSONStatus(w, http.StatusForbidden, map[string]string{
			"code": "unknownHost",
			"host": name,
			"error": fmt.Sprintf("nobody allowed %s here yet: open KnightLoader at its IP address and allow the name there, "+
				"or run knightloader allow-host", cmp.Or(name, "this name")),
		})
	})
}

// carriesKey reports whether r brings something a web page cannot have: an
// API token, a play link, or the way in of a tab the fortress opened.
func carriesKey(a *app.App, r *http.Request) bool {
	if _, opened := kitfortress.Opened(r); opened {
		return true
	}
	if _, ok := anyToken(a, tokenSecret(r)); ok {
		return true
	}
	return playTicketOpens(a, r)
}

// hostsAnswer is what the interface shows of the names. Asks is whether an
// unknown name is refused at the moment, which it is not while visitors sign
// in.
type hostsAnswer struct {
	Asks    bool     `json:"asks"`
	Allowed []string `json:"allowed"`
	Waiting []string `json:"waiting"`
}

func registerHosts(reg *Registry, a *app.App) {
	answer := func(w http.ResponseWriter) {
		v := hostsAnswer{
			// Nobody but the desktop window reaches the desktop app this way.
			Asks:    !asksSignIn(a) && buildinfo.Deployment != "desktop",
			Allowed: append([]string{}, a.Settings.Get().AllowedHosts...),
			Waiting: []string{},
		}
		if v.Asks {
			reg.hosts.mu.Lock()
			for _, name := range reg.hosts.waiting {
				if !ownHost(a, name) {
					v.Waiting = append(v.Waiting, name)
				}
			}
			reg.hosts.mu.Unlock()
		}
		writeJSON(w, v)
	}
	change := func(w http.ResponseWriter, edit func(names []string) []string) bool {
		_, err := a.Settings.Update(func(s *settings.Settings) bool {
			s.AllowedHosts = edit(s.AllowedHosts)
			return true
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return false
		}
		return true
	}

	reg.Add(http.MethodGet, "/api/hosts", "the host names this instance opens under while nobody has to sign in, and the ones it refused lately",
		func(w http.ResponseWriter, _ *http.Request) { answer(w) })
	reg.Add(http.MethodPost, "/api/hosts", "open under one more host name while nobody has to sign in",
		func(w http.ResponseWriter, r *http.Request) {
			name, ok := sentHost(w, r)
			if !ok {
				return
			}
			if hostname.AtHome(name) {
				writeRefusal(w, http.StatusBadRequest, "hostWorksAnyway", name+" works without being allowed", nil)
				return
			}
			if change(w, func(names []string) []string { return append(without(names, name), name) }) {
				reg.hosts.forget(name)
				answer(w)
			}
		})
	reg.Add(http.MethodPost, "/api/hosts/dismiss", "stop asking about a host name without allowing it",
		func(w http.ResponseWriter, r *http.Request) {
			if name, ok := sentHost(w, r); ok {
				reg.hosts.dismiss(name)
				answer(w)
			}
		})
	reg.Add(http.MethodDelete, "/api/hosts/{host}", "take a host name off the allowed ones",
		func(w http.ResponseWriter, r *http.Request) {
			if change(w, func(names []string) []string { return without(names, r.PathValue("host")) }) {
				answer(w)
			}
		})
}

// sentHost reads the name a request is about, and answers one that is none.
func sentHost(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		Host string `json:"host"`
	}
	if !decodeJSONUpTo(w, r, &body, 4<<10) {
		return "", false
	}
	name, err := hostname.Clean(body.Host)
	if err != nil {
		writeRefusal(w, http.StatusBadRequest, "hostNoName", err.Error(), nil)
	}
	return name, err == nil
}
