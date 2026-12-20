package streamtape

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// newSite serves /v/x9vek9lxJ4hDpZ as a video and every other id as gone,
// with the 404 Streamtape answers it with.
func newSite(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "video.html"
		if r.URL.Path != "/v/x9vek9lxJ4hDpZ" {
			name = "gone.html"
			w.WriteHeader(http.StatusNotFound)
		}
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestVideoAndEmbedLinksOfEveryDomainAreClaimedAsOneVideo(t *testing.T) {
	for raw, want := range map[string]string{
		"https://streamtape.com/v/x9vek9lxJ4hDpZ":                  "https://streamtape.com/v/x9vek9lxJ4hDpZ",
		"https://streamtape.com/v/x9vek9lxJ4hDpZ/Sintel.mp4":       "https://streamtape.com/v/x9vek9lxJ4hDpZ",
		"http://www.streamtape.cc/e/x9vek9lxJ4hDpZ":                "https://streamtape.com/v/x9vek9lxJ4hDpZ",
		"https://strcloud.link/e/x9vek9lxJ4hDpZ":                   "https://streamtape.com/v/x9vek9lxJ4hDpZ",
		"https://streamtape.com/":                                  "",
		"https://streamtape.com/get_video?id=x9vek9lxJ4hDpZ":       "",
		"https://872371861.tapecontent.net/radosgw/x9vek9lxJ4hDpZ": "",
		"https://example.com/v/x9vek9lxJ4hDpZ":                     "",
	} {
		got, ok := Normalize(raw)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func TestTheVideoPageNamesAndSizesTheVideo(t *testing.T) {
	srv := newSite(t)
	pause := InspectPause
	InspectPause = 0
	t.Cleanup(func() { InspectPause = pause })
	r := Resolver{Client: NewClient(srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{"https://streamtape.com/v/x9vek9lxJ4hDpZ", "https://streamtape.com/v/missing", "https://example.com/x"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Sintel (2010) 1080p.mp4", Size: 798207508},
		{Availability: core.AvailOffline},
		{},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTheDownloadTakesTheLinkThePagesScriptPutsTogether(t *testing.T) {
	srv := newSite(t)
	l, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://streamtape.cc/e/x9vek9lxJ4hDpZ", "")
	if err != nil {
		t.Fatal(err)
	}
	want := "https://streamtape.com/get_video?id=x9vek9lxJ4hDpZ&expires=1797440652&ip=F0uWKRWADy9XKxR&token=TETznROLAnPO&dl=1"
	if l.URL != want || l.Name != "Sintel (2010) 1080p.mp4" || l.Size != 798207508 || l.Headers["Referer"] != srv.URL+"/v/x9vek9lxJ4hDpZ" {
		t.Errorf("Unlock = %+v, want %s", l, want)
	}
}

func TestAGoneVideoIsGone(t *testing.T) {
	srv := newSite(t)
	if _, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://streamtape.com/v/missing", ""); !hoster.IsGone(err) {
		t.Errorf("Unlock = %v, want gone", err)
	}
}

func TestTheScriptsStringsAreJoinedAsTheBrowserWould(t *testing.T) {
	for expr, want := range map[string]string{
		`'//streamtape' + ('xcd.com/get?a=1').substring(1).substring(2)`: "//streamtape.com/get?a=1",
		`"/streamtape." + ''+ ('xcddcom/x').substring(1).substring(2)`:   "/streamtape.dcom/x",
		`'//streamtape'+ ('defg.com/x').substring(4)`:                    "//streamtape.com/x",
		`'//streamtape'+ ('defg.com/x').substring(4, 8)`:                 "//streamtape.com",
		`'a' + someVariable`: "",
	} {
		if got, _ := joinStrings(expr); got != want {
			t.Errorf("joinStrings(%s) = %q, want %q", expr, got, want)
		}
	}
}
