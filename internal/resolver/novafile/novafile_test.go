package novafile

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"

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
		"https://novafile.org/c8p9mueljplq":                              "https://novafile.org/c8p9mueljplq",
		"https://novafile.com/c8p9mueljplq/TheHigOfDesCriTheAftHeg.epub": "https://novafile.org/c8p9mueljplq",
		"http://www.novafile.org/C8P9MUELJPLQ.html":                      "https://novafile.org/c8p9mueljplq",
		"https://novafile.org/premium.html":                              "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the second form with its captcha straight away, and
// the captcha's answer goes to /ddl before the countdown.
func TestNovafilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t)})
}

func TestTheFilePageSizesTheFileInItsOwnUnits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<div id="file-info">
		<div class="name">TheHigOfDesCriTheAftHeg.epub</div>
		<div class="size">399.9 Kb</div>
	</div>`)
	}))
	defer srv.Close()
	r := xfs.Resolver{Site: Site, Client: xfs.NewClient(Site, srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{"https://novafile.org/c8p9mueljplq"})

	if got[0].Name != "TheHigOfDesCriTheAftHeg.epub" || got[0].Size != 409498 {
		t.Errorf("Inspect = %+v, want the epub of 399.9 KB", got[0])
	}
}

func TestAFileKeptForPremiumIsNamedAndHeldBack(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.pdf", Body: make([]byte, 2<<20), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	p, err := c.Open(context.Background(), c.NewSession(), link)

	if !errors.Is(err, xfs.ErrPremiumOnly) || p == nil || p.Name != "a.pdf" || p.Size != 2<<20 {
		t.Errorf("Open = %+v, %v; want the named file held back for premium", p, err)
	}
}
