package sharemods

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"strings"
	"testing"
	"time"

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
		"https://sharemods.com/y6qibm4n76er":              "https://sharemods.com/y6qibm4n76er",
		"https://sharemods.com/y6qibm4n76er/mod.rar.html": "https://sharemods.com/y6qibm4n76er",
		"http://www.sharemods.com/Y6QIBM4N76ER":           "https://sharemods.com/y6qibm4n76er",
		"https://sharemods.com/login/":                    "",
		"https://sharemods.com/?op=registration":          "",
		"https://sharemods.com/y6qibm4n76e":               "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the free form straight away and names and sizes the
// file in a box of its own.
func TestShareModsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestTheSignInStaysOffThePageBehindTheBrowserCheck(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 1, 0), TrafficMB: 1024})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	if _, err := c.SignIn(context.Background(), "fox", "badger", nil); err != nil {
		t.Fatalf("SignIn = %v", err)
	}
	for _, r := range srv.Requests() {
		if strings.Contains(r, "/login.html") {
			t.Errorf("the client asked for %s", r)
		}
	}
}
