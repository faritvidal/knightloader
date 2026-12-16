package rarefile

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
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

func TestEveryLinkFormIsClaimedAndWrittenAsTheSiteServesIt(t *testing.T) {
	for in, want := range map[string]string{
		"http://www.rarefile.net/04k08trdi7kp/ThirstForLove.part1.rar": "https://rarefile.net/04k08trdi7kp",
		"https://rarefile.net/0OEQIMMGM600.html":                       "https://rarefile.net/0oeqimmgm600",
		"http://www.rarefile.net/?op=registration":                     "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if Site.Home() != "http://www.rarefile.net" {
		t.Errorf("pages are read from %s, want plain HTTP under www", Site.Home())
	}
}

// The file page holds the second form with its countdown and captcha
// straight away. It hides the script's words for a missing file and for a
// wait of an hour on every page.
func TestRareFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t)})
}

func TestAFileOnACrashedServerIsGone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<font class="err">This server has crashed but we are still working for this server.<br><br> <h3>Please request RE-UPLOAD for this file from File owner/Uploader, where did you see this file links.</h3></font>`)
	}))
	defer srv.Close()
	pause := xfs.InspectPause
	xfs.InspectPause = 0
	t.Cleanup(func() { xfs.InspectPause = pause })
	r := xfs.Resolver{Site: Site, Client: xfs.NewClient(Site, srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{"http://www.rarefile.net/20gtq8tkb1qt"})

	if got[0].Availability != core.AvailOffline {
		t.Errorf("Inspect = %+v, want the file offline", got[0])
	}
}
