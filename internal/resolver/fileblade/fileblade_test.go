package fileblade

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
		"https://fileblade.com/2n6x2sd1hcmg":               "https://fileblade.com/2n6x2sd1hcmg",
		"https://fileblade.com/2n6x2sd1hcmg/LUTs.zip.html": "https://fileblade.com/2n6x2sd1hcmg",
		"http://www.fileblade.com/2N6X2SD1HCMG":            "https://fileblade.com/2n6x2sd1hcmg",
		"https://fileblade.com/pricing":                    "",
		"https://fileblade.com/2n6x2sd1hcm":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the size beside the name in its heading.
func TestFileBladesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

// An owner can keep files over 1 MB from free downloads, which the page after
// the free form says.
func TestAFileItsOwnerKeepsFromFreeDownloadsIsHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("2n6x2sd1hcmg", xfstest.File{Name: "badger.zip", Body: make([]byte, 1024), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
