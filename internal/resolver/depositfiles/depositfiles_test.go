package depositfiles

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

const (
	login    = "fox"
	password = "hunter2"
)

// fakeDFiles answers in the envelope the live API answers in.
type fakeDFiles struct {
	srv *httptest.Server

	mu       sync.Mutex
	gold     bool
	captcha  string
	files    map[string]string
	tokens   map[string]bool
	logins   int
	captchas []hoster.Captcha
}

func newFake(t *testing.T) *fakeDFiles {
	f := &fakeDFiles{gold: true, files: map[string]string{}, tokens: map[string]bool{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func refuse(w http.ResponseWriter, word string, code int) {
	json.NewEncoder(w).Encode(map[string]any{"status": "Error", "status_code": 0, "error": word, "error_code": code})
}

func (f *fakeDFiles) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r.ParseForm()
	switch r.URL.Path {
	case "/api/user/login":
		if r.Method != http.MethodPost {
			refuse(w, "", 3)
			return
		}
		if f.captcha != "" && r.PostForm.Get("cf-turnstile-response") != f.captcha {
			if r.PostForm.Get("cf-turnstile-response") != "" {
				refuse(w, "CaptchaInvalid", 105)
				return
			}
			refuse(w, "CaptchaRequired", 104)
			return
		}
		if r.PostForm.Get("login") != login || r.PostForm.Get("password") != password {
			refuse(w, "LoginInvalid", 101)
			return
		}
		f.logins++
		token := "tok/" + string(rune('a'+f.logins))
		f.tokens[token] = true
		mode, expires := "free", ""
		if f.gold {
			mode, expires = "gold", time.Now().AddDate(0, 2, 0).Format(time.DateTime)
		}
		json.NewEncoder(w).Encode(map[string]any{"status": "OK", "data": map[string]any{
			"token": token, "member_passkey": "pk", "mode": mode, "gold_expired": expires}})
	case "/api/download/file":
		if !f.tokens[r.URL.Query().Get("token")] {
			json.NewEncoder(w).Encode(map[string]any{"status": "OK", "data": map[string]any{"mode": "Guest"}})
			return
		}
		name, ok := f.files[r.URL.Query().Get("file_id")]
		if !ok {
			refuse(w, "FileDoesNotExist", 0)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"status": "OK", "data": map[string]any{"mode": "gold", "download_url": "https://fileshare1.dfiles.com/auth-x/" + name}})
	default:
		refuse(w, "", 0)
	}
}

type fakeEngine struct{ got chan string }

func (e *fakeEngine) Handover(_, url string, _ int, _ func(context.Context) (string, error)) {
	e.got <- url
}
func (e *fakeEngine) Pause(string)        {}
func (e *fakeEngine) Resume(string)       {}
func (e *fakeEngine) Remove(string, bool) {}

type updates struct {
	mu   sync.Mutex
	last core.Update
}

func (u *updates) add(_ string, up core.Update) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.last = up
}

func (f *fakeDFiles) backend() (*Backend, *fakeEngine, *updates) {
	eng := &fakeEngine{got: make(chan string, 2)}
	ups := &updates{}
	b := NewBackend(NewClient(f.srv.URL, f.srv.Client()), eng, ups.add)
	b.SetLogin(login, password)
	return b, eng, ups
}

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://dfiles.com/files/m6fqhrt0e":          "https://dfiles.com/files/m6fqhrt0e",
		"https://depositfiles.com/de/files/m6fqhrt0e": "https://dfiles.com/files/m6fqhrt0e",
		"http://www.depositfiles.org/files/m6fqhrt0e": "https://dfiles.com/files/m6fqhrt0e",
		"https://dfiles.eu/files/m6fqhrt0e/":          "https://dfiles.com/files/m6fqhrt0e",
	} {
		if got, ok := Normalize(raw); !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"https://dfiles.ru/files/m6fqhrt0e", "https://dfiles.com/", "https://dfiles.com/folders/abc"} {
		if _, ok := Normalize(raw); ok {
			t.Errorf("Normalize(%q) claimed it", raw)
		}
	}
}

func TestAGoldLoginDownloadsOnItsToken(t *testing.T) {
	f := newFake(t)
	f.files["m6fqhrt0e"] = "fox.mkv"
	b, eng, _ := f.backend()

	st := b.Check(context.Background())
	if !st.Checked || !st.Premium || st.Expiry.Before(time.Now().AddDate(0, 1, 0)) {
		t.Fatalf("status = %+v, want gold for two months", st)
	}
	if !(Resolver{Backend: b}).Match("https://depositfiles.com/files/m6fqhrt0e") {
		t.Error("the resolver does not claim a link on a checked gold login")
	}
	b.Download("t1", "https://depositfiles.com/files/m6fqhrt0e", nil, 4)
	select {
	case url := <-eng.got:
		if url != "https://fileshare1.dfiles.com/auth-x/fox.mkv" {
			t.Errorf("handed on %s", url)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was handed to the engine")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.logins != 1 {
		t.Errorf("signed in %d times, want the token of the check reused", f.logins)
	}
}

func TestATurnstileAtSignInGoesToTheCaptchaDesk(t *testing.T) {
	f := newFake(t)
	f.captcha = "turnstile-answer"
	b, _, _ := f.backend()
	b.Solve = func(_ context.Context, _ string, c hoster.Captcha) (string, error) {
		f.mu.Lock()
		f.captchas = append(f.captchas, c)
		f.mu.Unlock()
		return "turnstile-answer", nil
	}
	if st := b.Check(context.Background()); !st.Premium || st.Refused {
		t.Fatalf("status = %+v, want the login signed in past the captcha", st)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.captchas) != 1 || f.captchas[0].Kind != hoster.Turnstile || f.captchas[0].SiteKey != turnstileKey ||
		f.captchas[0].PageURL != f.srv.URL+"/login.php" {
		t.Errorf("captchas = %+v, want the sign-in form's Turnstile", f.captchas)
	}
}

func TestACaptchaNobodyAnswersTurnsTheLoginDown(t *testing.T) {
	f := newFake(t)
	f.captcha = "turnstile-answer"
	b, _, _ := f.backend()
	if st := b.Check(context.Background()); !st.Refused || !st.Captcha {
		t.Errorf("status = %+v, want a refusal that waits for a captcha", st)
	}
}

func TestEveryFailureReadsAsItsCause(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeDFiles)
		pass  string
		want  core.Reason
	}{
		{"a missing file is gone", func(*fakeDFiles) {}, password, core.ReasonGone},
		{"a free login stays with JDownloader", func(f *fakeDFiles) { f.gold = false }, password, core.ReasonAuth},
		{"a wrong password is the login", func(*fakeDFiles) {}, "wrong", core.ReasonAuth},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			c.setup(f)
			b, _, ups := f.backend()
			b.SetLogin(login, c.pass)
			b.Download("t1", "https://dfiles.com/files/nothere", nil, 1)
			deadline := time.Now().Add(10 * time.Second)
			for time.Now().Before(deadline) {
				ups.mu.Lock()
				last := ups.last
				ups.mu.Unlock()
				if last.Status == core.StatusError {
					if last.Reason != c.want {
						t.Errorf("failed as %+v, want %q", last, c.want)
					}
					return
				}
				time.Sleep(5 * time.Millisecond)
			}
			t.Fatal("the task never failed")
		})
	}
}

func TestATokenTheAPIDroppedIsSignedInAfresh(t *testing.T) {
	f := newFake(t)
	f.files["m6fqhrt0e"] = "fox.mkv"
	b, eng, _ := f.backend()
	b.Check(context.Background())
	f.mu.Lock()
	f.tokens = map[string]bool{}
	f.mu.Unlock()

	b.Download("t1", "https://dfiles.com/files/m6fqhrt0e", nil, 1)
	select {
	case <-eng.got:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was handed to the engine")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.logins != 2 {
		t.Errorf("signed in %d times, want once more for the dropped token", f.logins)
	}
}
