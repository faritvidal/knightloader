package filedot

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*.html
var testdata embed.FS

func pages(t *testing.T) fs.FS {
	sub, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://filedot.sc/50swcpj6uzem":            "https://filedot.sc/50swcpj6uzem",
		"https://filedot.sc/50swcpj6uzem/a.mp4.html": "https://filedot.sc/50swcpj6uzem",
		"http://www.filedot.sc/50SWCPJ6UZEM":         "https://filedot.sc/50swcpj6uzem",
		"https://filedot.to/50swcpj6uzem":            "https://filedot.sc/50swcpj6uzem",
		"https://filedot.xyz/50swcpj6uzem":           "https://filedot.sc/50swcpj6uzem",
		"https://filedot.st/50swcpj6uzem":            "https://filedot.sc/50swcpj6uzem",
		"https://filedot.top/50swcpj6uzem":           "https://filedot.sc/50swcpj6uzem",
		"https://filedot.sc/?op=registration":        "",
		"https://filedot.sc/50swcpj6uze":             "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// signOn answers a visitor without the sign-on cookie the way Filedot does:
// a cookie and a redirect to the challenge, from there to the response and
// from there back to the page asked for.
func signOn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("op") == "sso" && q.Has("challenge"):
			http.SetCookie(w, &http.Cookie{Name: "sso_response", Value: "z5eiiepw0pav", Path: "/"})
			http.Redirect(w, r, "/?op=sso&response=z5eiiepw0pav", http.StatusFound)
		case q.Get("op") == "sso" && q.Has("response"):
			back, err := r.Cookie("sso_back")
			if err != nil {
				http.Error(w, "no way back", http.StatusBadRequest)
				return
			}
			http.Redirect(w, r, back.Value, http.StatusFound)
		case func() bool { _, err := r.Cookie("sso_response"); return err != nil }():
			http.SetCookie(w, &http.Cookie{Name: "sso_challenge", Value: "ciw32t7f0mbm", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "sso_back", Value: r.URL.RequestURI(), Path: "/"})
			http.Redirect(w, r, "/?op=sso&challenge=ciw32t7f0mbm&dl=filedot.sc", http.StatusFound)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// Every page is first sent round the site's sign-on, which hands out the
// cookies the page is then shown for.
func TestTheSignOnRoundTripLeadsToTheFilePage(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	srv.GoneStatus = http.StatusNotFound
	live := srv.Add("50swcpj6uzem", xfstest.File{Name: "Fox and Badger.mp4", Body: make([]byte, 1024)})
	sso := httptest.NewServer(signOn(srv.Config.Handler))
	t.Cleanup(sso.Close)
	pause := xfs.InspectPause
	xfs.InspectPause = 0
	t.Cleanup(func() { xfs.InspectPause = pause })

	r := xfs.Resolver{Site: Site, Client: xfs.NewClient(Site, sso.URL, sso.Client())}
	got := r.Inspect(context.Background(), []string{live, "https://filedot.to/g0n3g0n3g0n3"})
	want := []resolver.LinkInfo{{Availability: core.AvailOnline, Name: "Fox and Badger.mp4"}, {Availability: core.AvailOffline}}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}
