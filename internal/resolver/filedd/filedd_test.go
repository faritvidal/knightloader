package filedd

import (
	"context"
	"embed"
	"errors"
	"io/fs"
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
		"http://www.filedd.com/xe66v35wq7uj":                     "https://filedd.com/xe66v35wq7uj",
		"https://filedd.com/xe66v35wq7uj.html":                   "https://filedd.com/xe66v35wq7uj",
		"http://filedd.com/XE66V35WQ7UJ/One_Piece.cbz":           "https://filedd.com/xe66v35wq7uj",
		"http://s03.filedd.com:182/d/xe66v35wq7uj/One_Piece.cbz": "",
		"http://www.filedd.com/?op=registration":                 "",
		"http://www.filedd.com/xe66v35wq7u":                      "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The site answers on plain HTTP under www only.
func TestPagesAreReadOverPlainHTTPUnderWWW(t *testing.T) {
	if got := Site.SignInPage(); got != "http://www.filedd.com/login.html" {
		t.Errorf("SignInPage = %q", got)
	}
}

// The file page holds the second form straight away, with the script's own
// digits, and writes the size in brackets after the name.
func TestFileddsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

func TestAFileOverTheFreeCapIsHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("xe66v35wq7uj", xfstest.File{Name: "a.bin", Body: make([]byte, 1024), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
