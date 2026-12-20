package filefox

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

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://filefox.cc/07bdfdxigt67":                                        "https://filefox.cc/07bdfdxigt67",
		"https://filefox.cc/07bdfdxigt67/ALS-Scan-2025-05-25-Newcummer-1080.mp4": "https://filefox.cc/07bdfdxigt67",
		"http://www.filefox.cc/07BDFDXIGT67.html":                                "https://filefox.cc/07bdfdxigt67",
		"https://filefox.cc/premium":                                             "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the second form with its captcha straight away, and
// the captcha's answer goes to /ddl before the countdown.
func TestFileFoxsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t)})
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
