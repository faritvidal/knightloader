package filefactory

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const (
	fileID  = "0a1b2c3d4e5"
	session = "session-token"
)

// site stands in for the pages, the download API, the auth route and the
// Convex backend, which answer from one server here.
type site struct {
	*httptest.Server

	mu        sync.Mutex
	page      []byte
	premium   bool
	countdown int
	initiated []map[string]string
}

func newSite(t *testing.T) *site {
	t.Helper()
	page, err := os.ReadFile("testdata/file.html")
	if err != nil {
		t.Fatal(err)
	}
	gone, err := os.ReadFile("testdata/gone.html")
	if err != nil {
		t.Fatal(err)
	}
	s := &site{page: page, premium: true, countdown: 45}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		signedIn := strings.Contains(r.Header.Get("Cookie"), sessionCookie+"="+session)
		switch {
		case r.URL.Path == "/file/"+fileID:
			body := s.page
			if signedIn && s.premium {
				body = []byte(strings.ReplaceAll(string(body), `\"userIsPremium\":false`, `\"userIsPremium\":true`))
			}
			_, _ = w.Write(body)
		case strings.HasPrefix(r.URL.Path, "/file/"):
			_, _ = w.Write(gone)
		case r.URL.Path == "/api/download/initiate":
			var ask map[string]string
			_ = json.NewDecoder(r.Body).Decode(&ask)
			s.initiated = append(s.initiated, ask)
			if ask["type"] == "free" && ask["waitTicket"] != "ticket-1" {
				w.WriteHeader(http.StatusTooEarly)
				_, _ = w.Write([]byte(`{"error":"Please wait for the countdown to finish before downloading.","errorCode":265,"waitSeconds":` +
					jsonNumber(s.countdown) + `,"waitTicket":"ticket-1"}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"downloadUrl":"/api/download/r2?hash=` + fileID + `&redirect=1&downloadToken=dl",` +
				`"url":"/api/download/r2?hash=` + fileID + `&redirect=1&downloadToken=dl","fileSize":318097037,"directDownload":true}`))
		case r.URL.Path == "/api/auth":
			var ask struct {
				Args struct {
					Params map[string]string `json:"params"`
				} `json:"args"`
			}
			_ = json.NewDecoder(r.Body).Decode(&ask)
			if ask.Args.Params["email"] != "john@example.com" || ask.Args.Params["password"] != "hunter2" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"[Request ID: 0] Server Error"}`))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: session, Path: "/", Secure: true, HttpOnly: true})
			_, _ = w.Write([]byte(`{"tokens":{"token":"` + session + `","refreshToken":"dummy"}}`))
		case r.URL.Path == "/api/query":
			if r.Header.Get("Authorization") != "Bearer "+session {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"code":"InvalidAuthHeader","message":"Could not parse JWT payload."}`))
				return
			}
			if !s.premium {
				_, _ = w.Write([]byte(`{"status":"success","value":{"email":"john@example.com","isPremium":false}}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"success","value":{"email":"john@example.com","isPremium":true,"premiumUntil":1830297600000}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func jsonNumber(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func (s *site) client() *Client { return NewClient(s.URL, s.URL, s.Client()) }

func (s *site) asked() []map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]string(nil), s.initiated...)
}

type handoff struct {
	url   string
	conns int
}

type fakeEngine struct{ got chan handoff }

func (f *fakeEngine) Handover(_, url string, conns int, _ func(context.Context) (string, error)) {
	f.got <- handoff{url, conns}
}
func (*fakeEngine) Pause(string)        {}
func (*fakeEngine) Resume(string)       {}
func (*fakeEngine) Remove(string, bool) {}

func awaitHandoff(t *testing.T, eng *fakeEngine) handoff {
	t.Helper()
	select {
	case h := <-eng.got:
		return h
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was handed to the engine")
		return handoff{}
	}
}

type updates struct {
	mu  sync.Mutex
	all []core.Update
}

func (u *updates) add(_ string, up core.Update) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.all = append(u.all, up)
}

func (u *updates) list() []core.Update {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]core.Update(nil), u.all...)
}

func TestFileLinksAreClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.filefactory.com/file/0a1b2c3d4e5":                       "https://www.filefactory.com/file/0a1b2c3d4e5",
		"http://filefactory.com/file/0A1B2C3D4E5/Rushmore.mkv":               "https://www.filefactory.com/file/0a1b2c3d4e5",
		"https://classic.filefactory.com/file/3qrmb0q1laln/n/Rushmore_mkv":   "https://www.filefactory.com/file/3qrmb0q1laln",
		"https://classic.filefactory.com/file/3qrmb0q1laln/Rushmore.mkv":     "https://www.filefactory.com/file/3qrmb0q1laln",
		"https://www.filefactory.com/preview/0a1b2c3d4e5":                    "https://www.filefactory.com/file/0a1b2c3d4e5",
		"https://www.filefactory.com/trafficshare/0123456789abcdef/3qrmb0q1": "",
		"https://www.filefactory.com/pricing":                                "",
		"https://example.com/file/0a1b2c3d4e5":                               "",
	} {
		got, ok := Normalize(raw)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func TestTheFilePageNamesAndSizesTheFile(t *testing.T) {
	s := newSite(t)
	got := inspect(context.Background(), s.client(), 0, []string{
		"https://www.filefactory.com/file/" + fileID, "https://www.filefactory.com/file/9z8y7x6w5v4", "https://example.com/x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: `Rushmore "Director's Cut" (1998).mkv`, Size: 318097037},
		{Availability: core.AvailOffline},
		{},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAPageThatChangedItsShapeIsNoProofTheFileIsGone(t *testing.T) {
	_, err := readPage(`<html><body><script>self.__next_f.push([1,"0:{}"])</script></body></html>`, fileID)
	if err == nil || hoster.IsGone(err) {
		t.Errorf("readPage = %v, want an error that is not a gone file", err)
	}
}

func TestAFreeDownloadSitsOutTheCountdownAndComesBackWithItsTicket(t *testing.T) {
	s := newSite(t)
	s.countdown = 120
	eng := &fakeEngine{got: make(chan handoff, 1)}
	ups := &updates{}
	b := NewFreeBackend(s.client(), eng, ups.add)
	var slept time.Duration
	b.Sleep = func(_ context.Context, d time.Duration) error { slept += d; return nil }

	b.Download("t1", "https://filefactory.com/file/"+fileID+"/Rushmore.mkv", nil, 8)
	got := awaitHandoff(t, eng)

	if got.url != s.URL+"/api/download/r2?hash="+fileID+"&redirect=1&downloadToken=dl" || got.conns != 1 {
		t.Errorf("handed on %s over %d connections, want the API's link made whole over one", got.url, got.conns)
	}
	if slept != 120*time.Second {
		t.Errorf("slept %v, want the 120 seconds the API asked for", slept)
	}
	asked := s.asked()
	if len(asked) != 2 || asked[0]["token"] != "page-token" || asked[0]["type"] != "free" || asked[1]["waitTicket"] != "ticket-1" {
		t.Errorf("the download API was asked %v, want the page's token for free, then again with the ticket", asked)
	}
	shown := false
	for _, u := range ups.list() {
		shown = shown || strings.Contains(u.Note, "Waiting for FileFactory:")
	}
	if !shown {
		t.Error("the countdown never showed on the task")
	}
}

func TestAFileKeptForPremiumFailsTheFreeDownloadWithoutAskingTheAPI(t *testing.T) {
	s := newSite(t)
	s.page = []byte(strings.ReplaceAll(string(s.page), `\"requiresPremium\":false`, `\"requiresPremium\":true`))
	eng := &fakeEngine{got: make(chan handoff, 1)}
	ups := &updates{}
	b := NewFreeBackend(s.client(), eng, ups.add)

	b.Download("t1", "https://www.filefactory.com/file/"+fileID, nil, 1)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if l := ups.list(); len(l) > 0 && l[len(l)-1].Status == core.StatusError {
			if u := l[len(l)-1]; u.Reason != core.ReasonAuth {
				t.Errorf("failed with %+v, want an account reason", u)
			}
			if len(s.asked()) != 0 {
				t.Error("the download API was asked for a file kept for premium")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the download never failed")
}

func TestAPremiumDownloadGoesOutWithoutACountdown(t *testing.T) {
	s := newSite(t)
	eng := &fakeEngine{got: make(chan handoff, 1)}
	b := NewBackend(s.client(), eng, (&updates{}).add)
	b.SetLogin("john@example.com", "hunter2")
	st := b.Check(context.Background())
	if !st.Premium || st.Refused || !st.Expiry.Equal(time.UnixMilli(1830297600000).UTC()) {
		t.Fatalf("the login reads %+v, want premium until the backend's date", st)
	}

	b.Download("t1", "https://www.filefactory.com/file/"+fileID, nil, 4)
	got := awaitHandoff(t, eng)

	if !strings.HasSuffix(got.url, "downloadToken=dl") || got.conns != 4 {
		t.Errorf("handed on %s over %d connections", got.url, got.conns)
	}
	if asked := s.asked(); len(asked) != 1 || asked[0]["type"] != "premium" {
		t.Errorf("the download API was asked %v, want one premium download", asked)
	}
}

func TestAWrongPasswordIsTurnedDown(t *testing.T) {
	s := newSite(t)
	b := NewBackend(s.client(), &fakeEngine{}, (&updates{}).add)
	b.SetLogin("john@example.com", "wrong")
	if st := b.Check(context.Background()); !st.Refused {
		t.Errorf("the login reads %+v, want it turned down", st)
	}
	if b.Ready() {
		t.Error("a login FileFactory turned down still claims links")
	}
}

func TestAFreeAccountLeavesItsLinksToTheFreeClient(t *testing.T) {
	s := newSite(t)
	s.premium = false
	b := NewBackend(s.client(), &fakeEngine{}, (&updates{}).add)
	b.SetLogin("john@example.com", "hunter2")
	if st := b.Check(context.Background()); st.Premium || st.Refused {
		t.Errorf("the login reads %+v, want a free account", st)
	}
	if (Resolver{Backend: b}).Match("https://www.filefactory.com/file/" + fileID) {
		t.Error("the premium client claims a link on a free account")
	}
	if !(FreeResolver{}).Match("https://www.filefactory.com/file/" + fileID) {
		t.Error("the free client leaves the link")
	}
}

func TestAnExpiredSessionReadsAsEnded(t *testing.T) {
	s := newSite(t)
	if _, err := s.client().Account(context.Background(), "old"); !errors.Is(err, errSession) {
		t.Errorf("Account with an unknown token = %v, want the session ended", err)
	}
}
