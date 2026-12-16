package app

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yetishare"
)

// hosterListFile is what scripts/hosterlist draws the README's logo grid and
// the manual's hoster page from.
const hosterListFile = "../../scripts/hosterlist/clients.json"

type listedHoster struct {
	ID      string   `json:"id"`
	Name    string   `json:"name,omitempty"`
	Package string   `json:"package"`
	Domains []string `json:"domains"`
	Login   bool     `json:"login"`
	Captcha bool     `json:"captcha"`
}

type listedDebrid struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Site   string `json:"site"`
	URL    string `json:"url"`
	Kind   string `json:"kind"`
	UserAs string `json:"userAs,omitempty"`
	PassAs string `json:"passAs,omitempty"`
}

type hosterList struct {
	Hosters []listedHoster `json:"hosters"`
	Debrid  []listedDebrid `json:"debrid"`
}

// The README and the manual list the hosters KnightLoader has a client of its
// own for and the debrid services it signs in to. Set KL_WRITE_HOSTERLIST=1 to
// write the list, then run scripts/hosterlist/gen.mjs.
func TestTheHosterListNamesEveryClientAndService(t *testing.T) {
	a := newCrawlApp(t, false)
	var list hosterList
	for _, res := range a.Registry.List() {
		hc, ok := res.(resolver.HosterClient)
		if !ok {
			continue
		}
		id := res.Info().ID
		var domains []string
		for _, d := range hc.Domains() {
			names := []string{d}
			if !strings.HasPrefix(d, "*.") {
				names = hostalias.Names(d)
			}
			for _, n := range names {
				if !slices.Contains(domains, n) {
					domains = append(domains, n)
				}
			}
		}
		be := a.backendFor(id)
		if be == nil {
			t.Fatalf("%s has a resolver but no backend", id)
		}
		// The web interface names every backend. These are the names the code
		// has, for a client the interface does not know yet.
		var name string
		if r, ok := res.(xfs.Resolver); ok {
			name = r.Site.Name
		} else if r, ok := res.(yetishare.Resolver); ok {
			name = r.Backend.Client().Site().Name
		} else if hb, ok := be.(*hoster.Backend); ok {
			name = hb.Name
		}
		captcha := asksCaptchas(be)
		if h := a.ownHosterFor(id); h != nil && h.free != nil {
			captcha = captcha || asksCaptchas(h.free.be)
		}
		list.Hosters = append(list.Hosters, listedHoster{
			ID:      id,
			Name:    name,
			Package: path.Base(reflect.TypeOf(res).PkgPath()),
			Domains: domains,
			Login:   ownLogin(domains[0]),
			Captcha: captcha,
		})
	}
	slices.SortFunc(list.Hosters, func(x, y listedHoster) int { return strings.Compare(x.ID, y.ID) })

	for _, svc := range accounts.Catalogue {
		if svc.Group != accounts.GroupDebrid {
			continue
		}
		u, err := url.Parse(svc.WhereURL)
		if err != nil {
			t.Fatal(err)
		}
		site := svc.Domain
		if site == "" {
			site = strings.TrimPrefix(u.Hostname(), "www.")
		}
		list.Debrid = append(list.Debrid, listedDebrid{
			ID: svc.ID, Name: svc.Label, Site: site, URL: "https://" + u.Hostname() + "/",
			Kind: string(svc.Kind), UserAs: string(svc.UserLabel), PassAs: string(svc.PassLabel),
		})
	}

	got, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("KL_WRITE_HOSTERLIST") != "" {
		if err := os.WriteFile(hosterListFile, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(hosterListFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), got) {
		t.Errorf("%s is out of date: run KL_WRITE_HOSTERLIST=1 go test ./internal/app -run %s, then node scripts/hosterlist/gen.mjs",
			hosterListFile, t.Name())
	}
}

// asksCaptchas reports whether b can put a captcha in front of the user. The
// backends of the own clients take their captcha answerer as a field named
// Solve, set only where the client has a captcha to ask. Every XFileSharing
// site gets one, so its site says whether it asks.
func asksCaptchas(b backend) bool {
	switch b := b.(type) {
	case *hoster.Backend:
		return b.AsksCaptchas()
	case *xfs.Backend:
		if b.Client().Site().NoCaptcha {
			return false
		}
	}
	v := reflect.Indirect(reflect.ValueOf(b))
	if v.Kind() != reflect.Struct {
		return false
	}
	f := v.FieldByName("Solve")
	return f.IsValid() && f.Kind() == reflect.Func && !f.IsNil()
}
