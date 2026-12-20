package apkadmin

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
		"https://apkadmin.com/0ye63fndpwmw":               "https://apkadmin.com/0ye63fndpwmw",
		"http://www.apkadmin.com/0YE63FNDPWMW/a.rar.html": "https://apkadmin.com/0ye63fndpwmw",
		"https://apkadmin.com/0ye63fndpwmw.html":          "https://apkadmin.com/0ye63fndpwmw",
		"https://apkadmin.com/?op=registration":           "",
		"https://apkadmin.com/0ye63fndpwm":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The second form is on the file page, so its countdown and captcha are the
// only ones.
func TestAPKadminsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

// APKadmin turns its sign-in page away, so the sign-in goes to the script's
// own form behind ?op=login.
func TestTheSignInUsesTheScriptsOwnForm(t *testing.T) {
	if got := Site.SignInPage(); got != "https://apkadmin.com/?op=login" {
		t.Errorf("SignInPage = %q", got)
	}
}
