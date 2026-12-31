package api

// The start call carries the answers about offline links and links already in
// the list, so the web page, the phone and a script all get the same questions
// and the same result.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/apitoken"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/confirm"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// collectorWithAnOfflineLink stages one link whose host answers 404 and one it
// serves, waits until the link check has said which is which, and hands back
// the start route's address and the two ids.
func collectorWithAnOfflineLink(t *testing.T, policy confirm.Policy) (a *app.App, url, dead, live string) {
	t.Helper()
	a = testApp(t)
	s := settings.Defaults()
	s.DownloadDir = t.TempDir()
	s.Crawl = false
	s.OfflineOnStart = string(policy)
	s.DupesOnStart = string(policy)
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	files := http.NewServeMux()
	files.HandleFunc("/here.bin", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) })
	host := httptest.NewServer(files)
	t.Cleanup(host.Close)
	// Runs before the host and the app close, or a download the test started
	// would still be writing into folders that are being removed.
	t.Cleanup(func() {
		waitUntil(t, "the started downloads to end", func() bool {
			for _, task := range a.Tasks() {
				switch task.Status {
				case core.StatusQueued, core.StatusRunning, core.StatusExtracting:
					return false
				}
			}
			return true
		})
	})

	created := a.AddLinks([]string{host.URL + "/gone.bin", host.URL + "/here.bin"}, "Batch")
	if len(created) != 2 {
		t.Fatalf("staged %d links, want 2", len(created))
	}
	for _, c := range created {
		if strings.HasSuffix(c.URL, "/gone.bin") {
			dead = c.ID
		} else {
			live = c.ID
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		checked := map[string]core.Availability{}
		for _, task := range a.TasksOf([]string{dead, live}) {
			checked[task.ID] = task.Online
		}
		if checked[dead] == core.AvailOffline && checked[live] == core.AvailOnline {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the link check never settled: %v", checked)
		}
		time.Sleep(20 * time.Millisecond)
	}

	reg := newRegistry()
	registerTasks(reg, a)
	mux := http.NewServeMux()
	reg.attach(mux, http.NotFoundHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return a, srv.URL + "/api/tasks/start", dead, live
}

func startCall(t *testing.T, url string, body any) (int, app.StartResult) {
	t.Helper()
	code, raw := postJSON(t, http.MethodPost, url, body)
	var res app.StartResult
	if code == http.StatusOK {
		if err := json.Unmarshal(raw, &res); err != nil {
			t.Fatalf("answer %s: %v", raw, err)
		}
	}
	return code, res
}

func stillCollected(a *app.App, id string) bool {
	for _, task := range a.TasksOf([]string{id}) {
		if task.ID == id {
			return task.Status == core.StatusCollected
		}
	}
	return false
}

func TestTheStartCallAsksWhenTheCallerCanAnswer(t *testing.T) {
	a, url, dead, live := collectorWithAnOfflineLink(t, confirm.Ask)

	code, res := startCall(t, url, map[string]any{"offline": "ask", "dupes": "ask"})

	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if res.AskOffline != 1 || res.Others != 1 || res.Started != 0 {
		t.Errorf("answer %+v, want one link to ask about, one other, nothing started", res)
	}
	if !stillCollected(a, dead) || !stillCollected(a, live) {
		t.Error("a link left the collector before the question was answered")
	}
}

func TestTheStartCallWithoutAnAnswerFollowsTheSetting(t *testing.T) {
	a, url, dead, live := collectorWithAnOfflineLink(t, confirm.Ask)

	code, res := startCall(t, url, map[string]any{})

	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if res.AskOffline != 0 || res.Started != 1 || res.OfflineLeft != 1 {
		t.Errorf("answer %+v, want the live link started and the offline one left", res)
	}
	if !stillCollected(a, dead) || stillCollected(a, live) {
		t.Error("want only the offline link still in the collector")
	}
}

func TestARememberedAnswerBecomesTheSetting(t *testing.T) {
	a, url, dead, _ := collectorWithAnOfflineLink(t, confirm.Ask)

	code, res := startCall(t, url, map[string]any{"offline": "include", "dupes": "exclude", "remember": true})

	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if res.Started != 2 || stillCollected(a, dead) {
		t.Errorf("answer %+v, want both links started", res)
	}
	got := a.Settings.Get()
	if got.OfflineOnStart != string(confirm.Include) || got.DupesOnStart != string(confirm.Exclude) {
		t.Errorf("OfflineOnStart = %q, DupesOnStart = %q, want the remembered include and exclude", got.OfflineOnStart, got.DupesOnStart)
	}
}

func TestTheStartCallRefusesWhatItCannotDo(t *testing.T) {
	a, url, dead, live := collectorWithAnOfflineLink(t, confirm.Ask)
	for _, c := range []struct {
		name string
		body map[string]any
	}{
		{"an answer it does not know", map[string]any{"offline": "maybe"}},
		{"a duplicates answer it does not know", map[string]any{"dupes": "maybe"}},
		{"remembering a duplicates question", map[string]any{"offline": "include", "dupes": "ask", "remember": true}},
		{"remembering a question", map[string]any{"offline": "ask", "remember": true}},
		{"remembering without an answer", map[string]any{"remember": true}},
		{"remembering a deletion", map[string]any{"offline": "exclude-and-remove", "remember": true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if code, _ := startCall(t, url, c.body); code != http.StatusBadRequest {
				t.Errorf("status %d, want %d", code, http.StatusBadRequest)
			}
		})
	}
	if !stillCollected(a, dead) || !stillCollected(a, live) {
		t.Error("a refused call started something")
	}
	if got := a.Settings.Get().OfflineOnStart; got != string(confirm.Ask) {
		t.Errorf("OfflineOnStart = %q, want it left at ask", got)
	}
}

func TestABodyThatDoesNotDecodeActsOnNoTask(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	id := stage(t, a, "https://host.example/kept.bin")[0].ID
	for _, path := range []string{"/api/tasks/start", "/api/tasks/restart", "/api/tasks/recheck"} {
		for _, body := range []string{`{"ids":"` + id + `"}`, `{"ids":[`} {
			resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("%s with %s answered %d, want 400", path, body, resp.StatusCode)
			}
		}
	}
	if !stillCollected(a, id) {
		t.Error("a body that did not decode started the collected link")
	}
	resp, err := http.Post(srv.URL+"/api/tasks/restart", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("a restart without a body answered %d, want 204", resp.StatusCode)
	}
}

func TestATokenWithoutAdminChangesNoSettingOnAStart(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	h := Handler(a)
	setPassword(t, a, "a-good-password")
	_, secret, err := scopedToken(a, "script", []apitoken.Scope{apitoken.ScopeRead, apitoken.ScopeControl})
	if err != nil {
		t.Fatal(err)
	}
	before := a.Settings.Get().OfflineOnStart
	for body, want := range map[string]int{
		`{"offline":"include","remember":true}`: http.StatusForbidden,
		`{"offline":"include"}`:                 http.StatusOK,
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/tasks/start", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+secret)
		if w := serve(h, r); w.Code != want {
			t.Errorf("%s = %d (%s), want %d", body, w.Code, w.Body, want)
		}
	}
	if got := a.Settings.Get().OfflineOnStart; got != before {
		t.Errorf("OfflineOnStart became %q", got)
	}
}
