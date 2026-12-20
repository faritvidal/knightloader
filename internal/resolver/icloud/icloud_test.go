package icloud

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// newAPI answers resolve with the saved answer, a shared video and a share
// that is gone, and keeps the ids each call asked for.
func newAPI(t *testing.T, asked *[][]string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != resolvePath {
			http.NotFound(w, r)
			return
		}
		var q struct {
			ShortGUIDs []struct{ Value string } `json:"shortGUIDs"`
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &q); err != nil {
			t.Error(err)
		}
		var ids []string
		for _, g := range q.ShortGUIDs {
			ids = append(ids, g.Value)
		}
		*asked = append(*asked, ids)
		saved, err := os.ReadFile("testdata/resolve.json")
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(strings.ReplaceAll(string(saved), "{SRV}", srv.URL)))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSharedFileLinksAreClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.icloud.com/iclouddrive/013pnd8NLJa8Ax1c5tcXyPmyQ#Router_setup": "https://www.icloud.com/iclouddrive/013pnd8NLJa8Ax1c5tcXyPmyQ",
		"https://icloud.com/iclouddrive/013pnd8NLJa8Ax1c5tcXyPmyQ":                  "https://www.icloud.com/iclouddrive/013pnd8NLJa8Ax1c5tcXyPmyQ",
		"https://www.icloud.com/sharedalbum/#B0aGWZuqDGKNWhd":                       "",
		"https://www.icloud.com/photos/":                                            "",
		"https://www.icloud.com/iclouddrive/":                                       "",
		"https://example.com/iclouddrive/013pnd8NLJa8Ax1c5tcXyPmyQ":                 "",
	} {
		got, ok := Normalize(raw)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func TestOneAskNamesAndSizesEveryShare(t *testing.T) {
	var asked [][]string
	api := newAPI(t, &asked)
	r := Resolver{Client: NewClient(api.URL, api.Client())}

	got := r.Inspect(context.Background(), []string{
		"https://www.icloud.com/iclouddrive/013pnd8NLJa8Ax1c5tcXyPmyQ#Router_setup",
		"https://www.icloud.com/iclouddrive/0ZkKpgouFpOW-DbEHvDSL2taQ",
		"https://example.com/x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Router setup walkthrough.mp4", Size: 75978578},
		{Availability: core.AvailOffline},
		{},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if len(asked) != 1 || len(asked[0]) != 2 {
		t.Errorf("asked %v, want both shares in one call", asked)
	}
}

func TestTheDownloadLinkCarriesTheFilesName(t *testing.T) {
	var asked [][]string
	api := newAPI(t, &asked)
	l, err := NewClient(api.URL, api.Client()).Unlock(context.Background(), "https://www.icloud.com/iclouddrive/013pnd8NLJa8Ax1c5tcXyPmyQ", "")
	if err != nil {
		t.Fatal(err)
	}
	want := api.URL + "/B/Af9MC-yo2kqb3_Idi3LMqhNR7Nw8ASOSc3nrbj4CBU1xi0hRqVbGhzgQ/Router%20setup%20walkthrough.mp4?o="
	if !strings.HasPrefix(l.URL, want) || l.Name != "Router setup walkthrough.mp4" || l.Size != 75978578 {
		t.Errorf("Unlock = %+v, want %s…", l, want)
	}
}

func TestAShareThatIsGoneIsGone(t *testing.T) {
	var asked [][]string
	api := newAPI(t, &asked)
	_, err := NewClient(api.URL, api.Client()).Unlock(context.Background(), "https://www.icloud.com/iclouddrive/0ZkKpgouFpOW-DbEHvDSL2taQ", "")
	if !hoster.IsGone(err) {
		t.Errorf("Unlock = %v, want gone", err)
	}
}

func TestASharedFolderIsTurnedDown(t *testing.T) {
	_, err := linkOf(result{RootRecord: &record{RecordType: "folder"}})
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonUnsupported {
		t.Errorf("linkOf = %v, want a folder refused as unsupported", err)
	}
}
