package ubiqfile

import (
	"context"
	"embed"
	"errors"
	"io/fs"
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
		"https://ubiqfile.com/bmlcvvrciu19":             "https://ubiqfile.com/bmlcvvrciu19",
		"https://ubiqfile.com/bmlcvvrciu19/a.mp4.html":  "https://ubiqfile.com/bmlcvvrciu19",
		"http://www.ubiqfile.com/BMLCVVRCIU19":          "https://ubiqfile.com/bmlcvvrciu19",
		"https://ubiqfile.com/?op=registration":         "",
		"https://u42.ubiqfile.com/d/ozlqnzhecr65/a.jpg": "",
		"https://ubiqfile.com/bmlcvvrciu1":              "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestUbiqFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

// A video kept from free downloads shows a player of stills from the
// download servers, whose addresses look like download links.

func TestAVideoKeptFromFreeDownloadsIsNamedAndSizedAndHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("bmlcvvrciu19", xfstest.File{Name: "Fox & Badger.rar", Body: make([]byte, 700<<10), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	got := xfs.Resolver{Site: Site, Client: c}.Inspect(context.Background(), []string{link})
	if want := (resolver.LinkInfo{Availability: core.AvailOnline, Name: "Fox & Badger.rar", Size: 700 << 10}); !slices.Equal(got, []resolver.LinkInfo{want}) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}

// /login sits behind Cloudflare's browser check, the script's own address of
// the form does not.
func TestTheSignInFormIsReadFromTheScriptsOwnAddress(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	srv.AddAccount("fox", xfstest.Account{Password: "badger"})
	if _, err := xfs.NewClient(Site, srv.URL, srv.Client()).SignIn(context.Background(), "fox", "badger", nil); err != nil {
		t.Fatalf("SignIn = %v", err)
	}
	if got := Site.SignInPage(); got != "https://ubiqfile.com/?op=login" {
		t.Errorf("SignInPage = %q", got)
	}
}
