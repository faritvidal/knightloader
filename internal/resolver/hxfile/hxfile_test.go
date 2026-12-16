package hxfile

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
		"https://hxfile.co/cevwbcv6ilp6":            "https://hxfile.co/cevwbcv6ilp6",
		"https://hxfile.co/cevwbcv6ilp6.html":       "https://hxfile.co/cevwbcv6ilp6",
		"https://hxfile.co/cevwbcv6ilp6/a.mp4.html": "https://hxfile.co/cevwbcv6ilp6",
		"http://www.hxfile.co/CEVWBCV6ILP6":         "https://hxfile.co/cevwbcv6ilp6",
		"https://hxfile.co/embed-cevwbcv6ilp6.html": "",
		"https://hxfile.co/?op=login":               "",
		"https://hxfile.co/cevwbcv6ilp":             "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The second form is on the file page, so its countdown and captcha are the
// only ones.
func TestHxfilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound})
}
