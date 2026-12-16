package uploady

import (
	"context"
	"embed"
	"errors"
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
		"https://uploady.io/3k8vq2zt5mna":                "https://uploady.io/3k8vq2zt5mna",
		"https://uploady.io/3k8vq2zt5mna/Fox.Badger.mkv": "https://uploady.io/3k8vq2zt5mna",
		"http://www.uploady.io/3K8VQ2ZT5MNA":             "https://uploady.io/3k8vq2zt5mna",
		"https://uploady.to/3k8vq2zt5mna":                "https://uploady.io/3k8vq2zt5mna",
		"https://uploadydl.com/3k8vq2zt5mna":             "",
		"https://uploady.io/?op=registration":            "",
		"https://uploady.io/3k8vq2zt5mn":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The free form goes in after the file page's two minutes, and only with the
// token the start of the countdown handed out.
func TestUploadysOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound,
		Countdown: 2 * time.Minute, TrafficLeft: 20480 << 20})
}

func TestAnAddressThatDownloadedTooRecentlyWaitsTheMinutesTheSiteNames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body><div class="dp-note is-err">Delay between downloads must not be less than 15 minutes</div></body></html>`))
	}))
	defer srv.Close()
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	_, err := c.Open(context.Background(), c.NewSession(), "https://uploady.io/3k8vq2zt5mna")
	var w *xfs.WaitError
	if !errors.As(err, &w) || w.Wait != 15*time.Minute {
		t.Errorf("Open = %v, want a wait of 15 minutes", err)
	}
}
