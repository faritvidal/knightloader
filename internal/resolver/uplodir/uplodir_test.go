package uplodir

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
		"https://uplod.ir/2p6gpc91d76k":                                 "https://uplod.ir/2p6gpc91d76k",
		"https://uplod.ir/2p6gpc91d76k/mlm-vpn-Setup-1.2.4-x64.rar.htm": "https://uplod.ir/2p6gpc91d76k",
		"http://www.uplod.ir/2P6GPC91D76K":                              "https://uplod.ir/2p6gpc91d76k",
		"https://uplod.ir/?op=registration":                             "",
		"https://uplod.ir/2p6gpc91d76":                                  "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The second form is on the file page, so its countdown and captcha are the
// only ones.
func TestUplodIrsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
