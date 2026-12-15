package cosmobox

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
		"https://cosmobox.org/2ualivf99ob9":               "https://cosmobox.org/2ualivf99ob9",
		"http://www.cosmobox.org/2UALIVF99OB9/a.rar.html": "https://cosmobox.org/2ualivf99ob9",
		"https://cosmobox.org/2ualivf99ob9.html":          "https://cosmobox.org/2ualivf99ob9",
		"https://cosmobox.org/?op=registration":           "",
		"https://cosmobox.org/2ualivf99ob":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestCosmoboxsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestADownloadLimitInHoursIsAWaitOfThoseHours(t *testing.T) {
	for page, want := range map[string]time.Duration{
		`<div class="alert">You have reached your download limit 5 files for 3 hours</div>`:  3 * time.Hour,
		`<div class="alert">You have downloaded 2 files per 1 hour</div>`:                    time.Hour,
		`<div class="alert">You have to wait 5 minutes, 10 seconds till next download</div>`: 5*time.Minute + 10*time.Second,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, page) }))
		c := xfs.NewClient(Site, srv.URL, srv.Client())
		_, err := c.Open(context.Background(), c.NewSession(), "https://cosmobox.org/2ualivf99ob9")
		srv.Close()
		var wait *xfs.WaitError
		if !errors.As(err, &wait) || wait.Wait != want {
			t.Errorf("%s: Open = %v, want a wait of %s", page, err, want)
		}
	}
}
