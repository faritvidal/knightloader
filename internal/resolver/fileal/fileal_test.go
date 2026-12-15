package fileal

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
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
		"https://file.al/8c20xjjay1sg":                   "https://file.al/8c20xjjay1sg",
		"https://file.al/8c20xjjay1sg/web_1126.rar.html": "https://file.al/8c20xjjay1sg",
		"http://www.file.al/8C20XJJAY1SG":                "https://file.al/8c20xjjay1sg",
		"https://1f.al/8c20xjjay1sg":                     "",
		"https://file.al/?op=registration":               "",
		"https://file.al/8c20xjjay1s":                    "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the free form with its countdown and captcha straight
// away and writes the size in a panel beside the name.
func TestFileAlsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestAFileForPremiumUsersIsStillNamedAndSized(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("8uy7crd0ywi2", xfstest.File{Name: "Fox & Badger.rar", Body: make([]byte, 700<<10), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	got := xfs.Resolver{Site: Site, Client: c}.Inspect(context.Background(), []string{link})
	if want := (resolver.LinkInfo{Availability: core.AvailOnline, Name: "Fox & Badger.rar", Size: 700 << 10}); !slices.Equal(got, []resolver.LinkInfo{want}) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
