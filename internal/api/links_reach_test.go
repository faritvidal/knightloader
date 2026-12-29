package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/apitoken"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// outsideFile is a link on the internet. lanFile stands for one in the home
// network, on a closed port of this machine so that a check of it reaches no
// other.
const (
	outsideFile = "https://203.0.113.9/film.bin"
	lanFile     = "http://127.0.0.1:9/config.bin"
)

func addedAndLeftOut(a *app.App) (added, leftOut []string) {
	for _, t := range a.Tasks() {
		added = append(added, t.URL)
	}
	for _, s := range a.SkippedLinks() {
		if s.Kind == "network" {
			leftOut = append(leftOut, s.URL)
		}
	}
	return added, leftOut
}

func wantOnlyTheOutsideFile(t *testing.T, what string, a *app.App) {
	t.Helper()
	added, leftOut := addedAndLeftOut(a)
	if !slices.Equal(added, []string{outsideFile}) || !slices.Equal(leftOut, []string{lanFile}) {
		t.Errorf("%s added %q and left out %q", what, added, leftOut)
	}
}

func uncrawled(t *testing.T, a *app.App) {
	t.Helper()
	s := a.Settings.Get()
	s.Crawl = false
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
}

func addingToken(t *testing.T, a *app.App) string {
	t.Helper()
	_, secret, err := scopedToken(a, "script", []apitoken.Scope{apitoken.ScopeRead, apitoken.ScopeAdd})
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func TestATokenWithoutAdminAddsLinksOnTheInternetAlone(t *testing.T) {
	t.Parallel()
	links := outsideFile + `\n` + lanFile
	list := base64.StdEncoding.EncodeToString([]byte(outsideFile + "\n" + lanFile))
	for _, c := range []struct{ name, path, body string }{
		{"links", "/api/links", `{"links":"` + links + `"}`},
		{"links with passwords", "/api/links", `{"links":"` + links + `","passwords":["a"]}`},
		{"links a page chose", "/api/links", `{"links":"` + links + `","page":"http://192.168.1.1/"}`},
		{"links a page chose with passwords", "/api/links", `{"links":"` + links + `","passwords":["a"],"page":"http://192.168.1.1/"}`},
		{"a container", "/api/containers/phone", `{"name":"links.txt","data":"` + list + `"}`},
	} {
		srv, a := lockedServer(t)
		uncrawled(t, a)
		if code, doc := callAPI(t, http.DefaultClient, srv.URL, http.MethodPost, c.path, c.body, addingToken(t, a)); code != http.StatusOK {
			t.Fatalf("%s answered %d: %v", c.name, code, doc)
		}
		wantOnlyTheOutsideFile(t, c.name, a)
	}
}

func TestATokenWithAdminAndAPairedDeviceAddLinksInTheHomeNetwork(t *testing.T) {
	t.Parallel()
	srv, a := lockedServer(t)
	uncrawled(t, a)
	_, admin, err := scopedToken(a, "owner", apitoken.AllScopes())
	if err != nil {
		t.Fatal(err)
	}
	callAPI(t, http.DefaultClient, srv.URL, http.MethodPost, "/api/links", `{"links":"`+lanFile+`"}`, admin)
	if added, _ := addedAndLeftOut(a); !slices.Equal(added, []string{lanFile}) {
		t.Errorf("a token with admin added %q", added)
	}

	paired, _, _, member, _ := groupServer(t)
	member(http.MethodPost, "/api/links", `{"links":"`+lanFile+`"}`)
	if added, _ := addedAndLeftOut(paired); !slices.Equal(added, []string{lanFile}) {
		t.Errorf("a paired device added %q", added)
	}
}

func TestAForwardedLinkOfATokenWithoutAdminStaysOnTheInternet(t *testing.T) {
	t.Parallel()
	here, a := lockedServer(t)
	there, peer := testServer(t)
	t.Cleanup(there.Close)
	uncrawled(t, peer)
	a.Federation.SetGroup(&servedMember{url: there.URL})
	body := `{"links":"` + outsideFile + `\n` + lanFile + `"}`
	callAPI(t, http.DefaultClient, here.URL, http.MethodPost, "/api/instances/"+nasID+"/links", body, addingToken(t, a))
	wantOnlyTheOutsideFile(t, "a forwarded call", peer)
}

func TestAHashInAForwardedCallDoesNotFreeItsLinks(t *testing.T) {
	t.Parallel()
	here, a := lockedServer(t)
	there, peer := testServer(t)
	t.Cleanup(there.Close)
	uncrawled(t, peer)
	a.Federation.SetGroup(&servedMember{url: there.URL})
	req, err := http.NewRequest(http.MethodPost, here.URL+"/api/instances/"+nasID+"/links", strings.NewReader(`{"links":"`+outsideFile+`\n`+lanFile+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.URL.RawQuery = "x#"
	req.Header.Set("Authorization", "Bearer "+addingToken(t, a))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	wantOnlyTheOutsideFile(t, "a forwarded call with a # in its query", peer)
}

func TestTheMCPToolsAddLinksOnTheInternetAlone(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	uncrawled(t, a)
	s := mcpSession(t, a, mcpClientToken(t, a, apitoken.ScopeAdd))
	callTool(t, s, "add_links", map[string]any{"links": []string{outsideFile, lanFile}})
	wantOnlyTheOutsideFile(t, "add_links", a)

	b := testApp(t)
	uncrawled(t, b)
	s = mcpSession(t, b, mcpClientToken(t, b, apitoken.ScopeAdd))
	callTool(t, s, "add_container", map[string]any{
		"fileName": "links.txt", "content": base64.StdEncoding.EncodeToString([]byte(outsideFile + "\n" + lanFile)),
	})
	wantOnlyTheOutsideFile(t, "add_container", b)
}

func TestWhatAnIndexerWroteLeadsNowhereInTheHomeNetwork(t *testing.T) {
	t.Parallel()
	a, srv, secret := downloadClientServer(t, nil)
	if _, doc := sabAddFile(t, srv, secret, "show.nzb", "", []byte(outsideFile+"\n"+lanFile)); doc["status"] != true {
		t.Fatalf("addfile answered %v", doc)
	}
	wantOnlyTheOutsideFile(t, "addfile", a)

	if _, doc := sabGet(t, srv, addingToken(t, a), map[string]string{"mode": "addurl", "name": lanFile}); doc["status"] == true {
		t.Errorf("addurl took a link into the home network from a token without admin: %v", doc)
	}
}

func TestATokenWithoutAdminHasNoTorrentFetchedFromTheHomeNetwork(t *testing.T) {
	t.Parallel()
	a, srv, _, _ := qbitServer(t, nil)
	var asked atomic.Int32
	inside := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	t.Cleanup(inside.Close)
	link := inside.URL + "/1.torrent"
	qbitBearer(t, srv, addingToken(t, a), "torrents/add", url.Values{"urls": {link}})
	if _, leftOut := addedAndLeftOut(a); asked.Load() != 0 || !slices.Equal(leftOut, []string{link}) {
		t.Errorf("the link was fetched %d times and %q left out", asked.Load(), leftOut)
	}
}

// The reach is process-wide, so this test does not run beside others.
func TestAPairedDeviceLooksAtFeedsOnTheInternetAlone(t *testing.T) {
	deviceFeedReach = httpx.ScopePublic
	t.Cleanup(func() { deviceFeedReach = httpx.ScopeLocal })
	_, _, _, member, owner := groupServer(t)
	var asked atomic.Int32
	feeds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>Funk</title></channel></rss>`))
	}))
	t.Cleanup(feeds.Close)
	for _, c := range []struct{ path, body string }{
		{"/api/feeds/test", `{"url":"` + feeds.URL + `"}`},
		{"/api/feeds/test", `{"url":"` + feeds.URL + `","kind":"channel"}`},
		{"/api/feeds/resolve", `{"url":"` + feeds.URL + `"}`},
		{"/api/feeds/resolve", `{"url":"` + strings.TrimPrefix(feeds.URL, "http://") + `"}`},
	} {
		status, out := member(http.MethodPost, c.path, c.body)
		var refusal struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(out, &refusal)
		if status != http.StatusForbidden || refusal.Code != "feedAtHome" || asked.Load() != 0 {
			t.Errorf("%s with %s answered %d %s after %d requests", c.path, c.body, status, out, asked.Load())
		}
	}
	if status, out := owner(http.MethodPost, "/api/feeds/resolve", `{"url":"`+feeds.URL+`"}`); status != http.StatusOK {
		t.Errorf("the owner's look at a feed at home answered %d: %s", status, out)
	}
}
