package pubgfile

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://pubg-file.si/00wrg9eqto6m":                    "https://pubg-file.si/00wrg9eqto6m",
		"https://pubg-file.si/00wrg9eqto6m/a.zip.html":         "https://pubg-file.si/00wrg9eqto6m",
		"http://www.pubg-file.si/00WRG9EQTO6M":                 "https://pubg-file.si/00wrg9eqto6m",
		"https://pubg-file.si/?op=login&redirect=00wrg9eqto6m": "",
		"https://pubg-file.si/00wrg9eqto6":                     "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestPubgFilePassesTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: nil, TrafficLeft: 20480 << 20})
}

// signInWall sends a visitor without a session to the sign-in page, as the
// site does with every file link.
func signInWall(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("xfss"); err != nil && r.Method == http.MethodGet && r.URL.Path != "/login.html" && r.URL.Path != "/" {
			http.Redirect(w, r, "/?op=login&redirect="+strings.Trim(r.URL.Path, "/"), http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func TestAFileLinkWaitsForASignedInSession(t *testing.T) {
	srv := xfstest.New(t, Site.Host, nil)
	link := srv.Add("00wrg9eqto6m", xfstest.File{Name: "Fox and Badger.zip", Body: make([]byte, 1024)})
	srv.AddAccount("fox", xfstest.Account{Password: "badger"})
	wall := httptest.NewServer(signInWall(srv.Config.Handler))
	t.Cleanup(wall.Close)
	c := xfs.NewClient(Site, wall.URL, wall.Client())

	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open without a session = %v, want it held for a login", err)
	}
	s, err := c.SignIn(context.Background(), "fox", "badger", nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.Open(context.Background(), s, link)
	if err != nil || p.Name != "Fox and Badger.zip" {
		t.Errorf("Open signed in = %+v, %v; want the file page", p, err)
	}
}
