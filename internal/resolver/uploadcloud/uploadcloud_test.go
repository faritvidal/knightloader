package uploadcloud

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
		"https://uploadcloud.pro/08w68opgwdej":                 "https://uploadcloud.pro/08w68opgwdej",
		"https://www.uploadcloud.pro/08w68opgwdej/Sculpts.rar": "https://uploadcloud.pro/08w68opgwdej",
		"http://www.uploadcloud.pro/08W68OPGWDEJ.html":         "https://uploadcloud.pro/08w68opgwdej",
		"https://www.uploadcloud.pro/register.html":            "",
		"https://uploadcloud.pro/08w68opgwde":                  "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the size in bold after "Size:", and the second form
// counts down behind a hidden span and asks for an hCaptcha.
func TestUploadCloudsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestAFileForPremiumUsersOnlyIsHeldForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("08w68opgwdej", xfstest.File{Name: "badger.rar", Body: make([]byte, 1024), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
