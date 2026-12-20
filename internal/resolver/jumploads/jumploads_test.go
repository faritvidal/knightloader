package jumploads

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// newSite serves the test pages by id, with the download server pointed at
// itself.
func newSite(t *testing.T, pages map[string]string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "gone.html"
		if p, ok := pages[strings.TrimPrefix(r.URL.Path, "/file/")]; ok {
			name = p
		}
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
			return
		}
		body := strings.ReplaceAll(string(b), "{SRVQ}", url.QueryEscape(srv.URL+"/"))
		_, _ = w.Write([]byte(strings.ReplaceAll(body, "{SRV}", srv.URL+"/")))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFileLinksAreClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.jumploads.com/file/a0NKMVJ4TWwwdEUwRE4xeVhnNVlPZz09":            "https://www.jumploads.com/file/a0NKMVJ4TWwwdEUwRE4xeVhnNVlPZz09",
		"http://jumploads.com/file/-9fwppXyKBx0R5IiBZtonA/Moonrise-Kingdom.mkv":      "https://www.jumploads.com/file/-9fwppXyKBx0R5IiBZtonA",
		"https://goloady.com/file/0_YKQp6459kBZYpTlnT4lw":                            "https://www.jumploads.com/file/0_YKQp6459kBZYpTlnT4lw",
		"https://www.jumploads.com/folder/a0NKMVJ4TWwwdEUwRE4xeVhnNVlPZz09":          "",
		"https://www.jumploads.com/premium":                                          "",
		"https://www.jumploads.com/file/a0NKMVJ4TWwwdEUwRE4xeVhnNVlPZz09/a/b":        "",
		"https://example.com/file/a0NKMVJ4TWwwdEUwRE4xeVhnNVlPZz09":                  "",
		"https://j2a.jumploads.com/dll/k3y0000000000000000000000000000/dG9rZW4tZm9y": "",
	} {
		got, ok := Normalize(raw)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func TestTheFilePageNamesAndSizesEveryFile(t *testing.T) {
	srv := newSite(t, map[string]string{"free": "file.html", "pro": "premium.html"})
	pause := InspectPause
	InspectPause = 0
	t.Cleanup(func() { InspectPause = pause })
	r := Resolver{Client: NewClient(srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{
		"https://www.jumploads.com/file/free", "https://www.jumploads.com/file/pro",
		"https://www.jumploads.com/file/missing", "https://example.com/x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Moonrise Kingdom (2012).mkv", Size: 3250586},
		{Availability: core.AvailOnline, Name: "Rushmore.mkv", Size: 1017723},
		{Availability: core.AvailOffline},
		{},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAFreeDownloadTakesThePagesOwnLinkOverOneConnection(t *testing.T) {
	srv := newSite(t, map[string]string{"free": "file.html"})
	l, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://goloady.com/file/free", "")
	if err != nil {
		t.Fatal(err)
	}
	want := srv.URL + "/dll/k3y0000000000000000000000000000/dG9rZW4tZm9yLWEtZnJlZS1kb3dubG9hZA=="
	if l.URL != want || l.Conns != 1 || l.Name != "Moonrise Kingdom (2012).mkv" || l.Headers["Referer"] != "https://www.jumploads.com/file/free" {
		t.Errorf("Unlock = %+v, want %s over one connection", l, want)
	}
}

func TestTheLinkIsPutTogetherWhenThePageOnlyNamesItsParts(t *testing.T) {
	body := `<div class="free-downloader rel" data-srv="https%3A%2F%2Fj2a.jumploads.com%2F" data-dl="dG9r" data-dlk="k3y">`
	got, err := freeLink(body)
	if err != nil || got != "https://j2a.jumploads.com/dll/k3y/dG9r" {
		t.Errorf("freeLink = %q, %v", got, err)
	}
}

func TestAFileKeptForPremiumIsRefusedForTheAccount(t *testing.T) {
	srv := newSite(t, map[string]string{"pro": "premium.html"})
	_, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://www.jumploads.com/file/pro", "")
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonAuth {
		t.Errorf("Unlock = %v, want a refusal for the account", err)
	}
}

func TestTheDailyLimitAndADownServerAreWaitedOut(t *testing.T) {
	for srv, reason := range map[string]core.Reason{"dlreached": core.ReasonLimit, "serverblocked": core.ReasonUnavailable} {
		_, err := freeLink(`<div class="free-downloader rel" data-srv="` + srv + `" data-dl="dG9r" data-dlk="k3y">`)
		var w *hoster.WaitError
		if !errors.As(err, &w) || w.Reason != reason {
			t.Errorf("freeLink with %s = %v, want a wait for %v", srv, err, reason)
		}
	}
}
