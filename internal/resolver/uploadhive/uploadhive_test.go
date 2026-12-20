package uploadhive

import (
	"embed"
	"io/fs"
	"net/http"
	"testing"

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
		"https://uploadhive.com/5idphwae90yt":               "https://uploadhive.com/5idphwae90yt",
		"http://www.uploadhive.com/5IDPHWAE90YT/a.rar.html": "https://uploadhive.com/5idphwae90yt",
		"https://uploadhive.com/5idphwae90yt.html":          "https://uploadhive.com/5idphwae90yt",
		"https://uploadhive.com/?op=registration":           "",
		"https://uploadhive.com/5idphwae90y":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The second form is on the file page, so its countdown and captcha are the
// only ones.
func TestUploadHivesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
