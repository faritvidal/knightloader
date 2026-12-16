package hexload

import (
	"embed"
	"io/fs"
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
		"https://hexload.com/wq7r2k9m4xza":            "https://hexload.com/wq7r2k9m4xza",
		"https://hexload.com/wq7r2k9m4xza/a.rar.html": "https://hexload.com/wq7r2k9m4xza",
		"https://hexload.com/wq7r2k9m4xza/a.rar":      "https://hexload.com/wq7r2k9m4xza",
		"http://www.hexload.com/WQ7R2K9M4XZA":         "https://hexload.com/wq7r2k9m4xza",
		"https://hexupload.net/wq7r2k9m4xza":          "https://hexload.com/wq7r2k9m4xza",
		"https://hexload.com/embed-wq7r2k9m4xza.html": "",
		"https://hexload.com/?op=registration":        "",
		"https://hexload.com/wq7r2k9m4xz":             "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The second form's countdown is the one its script runs, not the shorter
// one hidden beside it, and the link page hands the link out in base64.
func TestHexloadsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), LoginCaptcha: true, TrafficLeft: 20480 << 20})
}
