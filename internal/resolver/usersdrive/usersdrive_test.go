package usersdrive

import (
	"embed"
	"io/fs"
	"net/http"
	"net/url"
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
		"https://usersdrive.com/nzhsukit148p":          "https://usersdrive.com/nzhsukit148p",
		"https://usersdrive.com/nzhsukit148p.html":     "https://usersdrive.com/nzhsukit148p",
		"http://www.usersdrive.com/NZHSUKIT148P/a.zip": "https://usersdrive.com/nzhsukit148p",
		"https://usersdrive.com/users/fox":             "",
		"https://usersdrive.com/?op=registration":      "",
		"https://usersdrive.com/nzhsukit148":           "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the free form with its countdown and Turnstile check
// straight away, and names the file in a heading of its own.
func TestUsersDrivesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestTheFreeFormSaysNoAdBlockerIsRunning(t *testing.T) {
	f := xfs.Form{Op: "download2", Fields: url.Values{"op": {"download2"}, "adblock_detected": {""}}}
	Site.Adjust(&f, "")
	if got := f.Fields.Get("adblock_detected"); got != "0" {
		t.Errorf("adblock_detected = %q, want 0", got)
	}
}
