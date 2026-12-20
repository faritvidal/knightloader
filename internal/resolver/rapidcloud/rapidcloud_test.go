package rapidcloud

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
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
		"https://rapidcloud.cc/2ksjeazg77xj":                      "https://rapidcloud.cc/2ksjeazg77xj",
		"https://rapidcloud.cc/2ksjeazg77xj/Video_Scene.wmv.html": "https://rapidcloud.cc/2ksjeazg77xj",
		"http://www.rapidcloud.cc/2KSJEAZG77XJ":                   "https://rapidcloud.cc/2ksjeazg77xj",
		"https://rapidcloud.cc/users/virvoyeur":                   "",
		"https://rapidcloud.cc/2ksjeazg77x":                       "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the second form with its countdown and captcha
// straight away, beside a preview whose stream is not the download.
func TestRapidCloudsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestAFileSoldOnItsOwnIsHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("2ksjeazg77xj", xfstest.File{Name: "badger.mp4", Body: make([]byte, 1024), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
