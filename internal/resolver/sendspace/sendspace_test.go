package sendspace

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// newSite serves /file/v765gd as a file and every other id as gone, with the
// 404 Sendspace answers it with. extra replaces the file page's body.
func newSite(t *testing.T, extra string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "file.html"
		if r.URL.Path != "/file/v765gd" {
			name = "gone.html"
			w.WriteHeader(http.StatusNotFound)
		}
		if extra != "" && name == "file.html" {
			_, _ = w.Write([]byte(extra))
			return
		}
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(strings.ReplaceAll(string(b), "{SRV}", srv.URL)))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFileLinksAreClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.sendspace.com/file/v765gd":                  "https://www.sendspace.com/file/v765gd",
		"http://sendspace.com/file/V765GD":                       "https://www.sendspace.com/file/v765gd",
		"https://www.sendspace.com/pro/dl/v765gd":                "",
		"https://www.sendspace.com/folder/abc123":                "",
		"https://fs03n3.sendspace.com/dl/fd57c7/6b21b4/v765gd/x": "",
		"https://example.com/file/v765gd":                        "",
	} {
		got, ok := Normalize(raw)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func TestTheFilePageNamesAndSizesTheFile(t *testing.T) {
	srv := newSite(t, "")
	pause := InspectPause
	InspectPause = 0
	t.Cleanup(func() { InspectPause = pause })
	r := Resolver{Client: NewClient(srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{"https://www.sendspace.com/file/v765gd", "https://www.sendspace.com/file/gone00", "https://example.com/x"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "NetCat GUI v1.3.exe", Size: 5714739},
		{Availability: core.AvailOffline},
		{},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTheDownloadTakesThePagesButton(t *testing.T) {
	srv := newSite(t, "")
	l, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://www.sendspace.com/file/v765gd", "")
	if err != nil {
		t.Fatal(err)
	}
	want := srv.URL + "/dl/fd57c7931137b32dde1095cc539ea477/6b21b45c6cff8396/v765gd/NetCat%20GUI%20v1.3.exe"
	if l.URL != want || l.Conns != 1 || l.Name != "NetCat GUI v1.3.exe" || l.Headers["Referer"] != srv.URL+"/file/v765gd" {
		t.Errorf("Unlock = %+v, want %s over one connection", l, want)
	}
}

func TestAGoneFileIsGone(t *testing.T) {
	srv := newSite(t, "")
	if _, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://www.sendspace.com/file/gone00", ""); !hoster.IsGone(err) {
		t.Errorf("Unlock = %v, want gone", err)
	}
}

func TestTheDailyLimitIsWaitedOutForAsLongAsThePageSays(t *testing.T) {
	srv := newSite(t, `<div class="errorbox-bad">You have reached your daily download limit of 2GB. You can download again in 3h 20m</div>`)
	_, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://www.sendspace.com/file/v765gd", "")
	var w *hoster.WaitError
	if !errors.As(err, &w) || w.Wait != 3*time.Hour+21*time.Minute || w.Reason != core.ReasonLimit {
		t.Errorf("Unlock = %v, want a wait of 3 h 21 min", err)
	}
}

func TestAFileLockedWithAPasswordIsRefused(t *testing.T) {
	srv := newSite(t, `<form method="post"><input type="password" name="filepassword"></form>`)
	_, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://www.sendspace.com/file/v765gd", "")
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonAuth {
		t.Errorf("Unlock = %v, want a refusal for the password", err)
	}
}
