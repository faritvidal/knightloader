package icerbox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const (
	email    = "john@example.com"
	password = "hunter2"
	token    = "token-of-john"
)

// fakeIcerBox answers as the API does: files?ids= for anyone, the rest on a
// bearer token, and 429 where it wants a reCAPTCHA.
type fakeIcerBox struct {
	srv *httptest.Server

	mu            sync.Mutex
	premium       bool
	downloaded    int64
	files         map[string]File
	loginCaptcha  string
	ticketCaptcha string
	logins        int
	captchas      []hoster.Captcha
}

func newFake(t *testing.T) *fakeIcerBox {
	f := &fakeIcerBox{premium: true, files: map[string]File{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIcerBox) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r.ParseForm()
	reply := func(status int, body any) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(body)
	}
	method := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	if method == "files" {
		data := []File{}
		for _, id := range strings.Split(r.Form.Get("ids"), ",") {
			if fl, ok := f.files[id]; ok {
				fl.ID = id
				data = append(data, fl)
			}
		}
		reply(200, map[string]any{"data": data})
		return
	}
	if method == "auth/login" {
		switch {
		case f.loginCaptcha != "" && r.PostForm.Get("g-recaptcha-response") != f.loginCaptcha:
			reply(429, map[string]string{"message": "Too Many Attempts."})
		case r.PostForm.Get("email") != email || r.PostForm.Get("password") != password:
			reply(401, map[string]string{"message": "invalid_credentials"})
		default:
			f.logins++
			reply(200, map[string]string{"token": token})
		}
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+token {
		reply(401, []string{"user_not_found"})
		return
	}
	switch method {
	case "user/account":
		reply(200, map[string]any{"data": map[string]any{
			"has_premium":      f.premium,
			"premium":          map[string]string{"date": "2027-03-01 12:00:00.000000"},
			"package":          map[string]int64{"bandwidth": 1 << 40, "volume": 50 << 30},
			"downloaded":       f.downloaded,
			"downloaded_today": 10 << 30,
		}})
	case "dl/ticket":
		fl, ok := f.files[r.PostForm.Get("file")]
		switch {
		case !ok:
			reply(404, map[string]string{"message": "file_not_found"})
		case f.ticketCaptcha != "" && r.PostForm.Get("g-recaptcha-response") != f.ticketCaptcha:
			reply(429, map[string]string{"message": "Too Many Attempts."})
		default:
			reply(200, map[string]string{"url": "https://s12.icerbox.com/dl/" + fl.Name})
		}
	default:
		reply(404, map[string]string{"message": "not_found"})
	}
}

// answer has Solve record each captcha and answer it with want.
func (f *fakeIcerBox) answer(want string) hoster.Solve {
	return func(_ context.Context, _ string, c hoster.Captcha) (string, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.captchas = append(f.captchas, c)
		return want, nil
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
	mu  sync.Mutex
	all []core.Update
}

func (u *updates) add(_ string, up core.Update) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.all = append(u.all, up)
}

func (u *updates) failure(t *testing.T) core.Update {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		u.mu.Lock()
		i := slices.IndexFunc(u.all, func(up core.Update) bool { return up.Status == core.StatusError })
		var up core.Update
		if i >= 0 {
			up = u.all[i]
		}
		u.mu.Unlock()
		if i >= 0 {
			return up
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the task never failed")
	return core.Update{}
}

func newBackend(f *fakeIcerBox) (*Backend, *fakeEngine, *updates) {
	eng := &fakeEngine{got: make(chan string, 2)}
	ups := &updates{}
	return NewBackend(NewClient(f.srv.URL, f.srv.Client()), eng, ups.add), eng, ups
}

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://icerbox.com/AB12CD34":              "https://icerbox.com/AB12CD34",
		"http://www.icerbox.com/AB12CD34/a.zip":     "https://icerbox.com/AB12CD34",
		"https://icerbox.com/AB12CD34/holiday.rar/": "https://icerbox.com/AB12CD34",
	} {
		if got, ok := Normalize(raw); !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"https://icerbox.com/", "https://icerbox.com/ab12cd34", "https://icerbox.com/folder/AB12CD34", "https://example.com/AB12CD34"} {
		if _, ok := Normalize(raw); ok {
			t.Errorf("Normalize(%q) claimed it", raw)
		}
	}
}

func TestAPremiumLoginDownloadsOnItsTicket(t *testing.T) {
	f := newFake(t)
	f.files["AB12CD34"] = File{Name: "file_1.zip", Size: 2010338, Status: "active"}
	b, eng, ups := newBackend(f)
	b.SetLogin(email, password)

	st := b.Check(context.Background())
	wantEnd := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	if !st.Checked || !st.Premium || !st.Expiry.Equal(wantEnd) || st.TrafficLeft != 40<<30 || st.TrafficMax != 50<<30 {
		t.Fatalf("status = %+v, want premium until %v with 40 GiB left today", st, wantEnd)
	}
	if !(Resolver{Backend: b}).Match("https://icerbox.com/AB12CD34") {
		t.Error("the resolver does not claim a link on a checked premium login")
	}
	b.Download("t1", "https://icerbox.com/AB12CD34", nil, 1)
	select {
	case got := <-eng.got:
		if got != "https://s12.icerbox.com/dl/file_1.zip" {
			t.Errorf("handed on %q, want the ticket's url", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was handed to the engine")
	}
	ups.mu.Lock()
	named := slices.ContainsFunc(ups.all, func(u core.Update) bool { return u.Name == "file_1.zip" && u.Size == 2010338 })
	ups.mu.Unlock()
	if !named {
		t.Error("the task was never named")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.logins != 1 {
		t.Errorf("signed in %d times, want the token of the check reused", f.logins)
	}
}

func TestTheSignInCaptchaGoesToTheCaptchaDesk(t *testing.T) {
	f := newFake(t)
	f.loginCaptcha = "recaptcha-answer"
	b, _, _ := newBackend(f)
	b.Solve = f.answer("recaptcha-answer")
	b.SetLogin(email, password)
	if st := b.Check(context.Background()); !st.Checked || !st.Premium {
		t.Fatalf("status = %+v, want the login signed in past the captcha", st)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.captchas) != 1 || f.captchas[0].Kind != hoster.Recaptcha || f.captchas[0].SiteKey != loginKey ||
		f.captchas[0].PageURL != f.srv.URL+"/login" {
		t.Errorf("captchas = %+v, want the sign-in page's reCAPTCHA", f.captchas)
	}
}

func TestASignInCaptchaNobodyAnswersTurnsTheLoginDown(t *testing.T) {
	f := newFake(t)
	f.loginCaptcha = "recaptcha-answer"
	b, _, _ := newBackend(f)
	b.SetLogin(email, password)
	if st := b.Check(context.Background()); !st.Refused || !st.Captcha {
		t.Errorf("status = %+v, want a refusal that waits for a captcha", st)
	}
}

func TestATicketCaptchaIsAnsweredBeforeTheDownload(t *testing.T) {
	f := newFake(t)
	f.files["AB12CD34"] = File{Name: "file_1.zip", Size: 1 << 20, Status: "active"}
	f.ticketCaptcha = "ticket-answer"
	b, eng, _ := newBackend(f)
	b.Solve = f.answer("ticket-answer")
	b.SetLogin(email, password)
	b.Download("t1", "https://icerbox.com/AB12CD34", nil, 1)
	select {
	case <-eng.got:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was handed to the engine")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.captchas) != 1 || f.captchas[0].SiteKey != downloadKey || f.captchas[0].PageURL != f.srv.URL+"/AB12CD34" {
		t.Errorf("captchas = %+v, want the file page's reCAPTCHA", f.captchas)
	}
}

func TestEveryFailureReadsAsItsCause(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeIcerBox, *Backend)
		link  string
		want  core.Reason
	}{
		{"a missing file is gone", func(*fakeIcerBox, *Backend) {}, "https://icerbox.com/ZZ99ZZ99", core.ReasonGone},
		{"a deleted file is gone", func(f *fakeIcerBox, _ *Backend) { f.files["AB12CD34"] = File{Name: "x.zip", Status: "deleted"} }, "https://icerbox.com/AB12CD34", core.ReasonGone},
		{"a free login cannot download", func(f *fakeIcerBox, _ *Backend) { f.premium = false }, "https://icerbox.com/AB12CD34", core.ReasonAuth},
		{"a spent package is the limit", func(f *fakeIcerBox, _ *Backend) { f.downloaded = 1 << 40 }, "https://icerbox.com/AB12CD34", core.ReasonLimit},
		{"an unanswered ticket captcha waits for one", func(f *fakeIcerBox, _ *Backend) { f.ticketCaptcha = "x" }, "https://icerbox.com/AB12CD34", core.ReasonCaptcha},
		{"a wrong answer reads as the captcha", func(f *fakeIcerBox, b *Backend) { f.ticketCaptcha = "x"; b.Solve = f.answer("y") }, "https://icerbox.com/AB12CD34", core.ReasonCaptcha},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			f.files["AB12CD34"] = File{Name: "file_1.zip", Size: 2010338, Status: "active"}
			b, _, ups := newBackend(f)
			c.setup(f, b)
			b.SetLogin(email, password)
			b.Download("t1", c.link, nil, 1)
			if u := ups.failure(t); u.Reason != c.want {
				t.Errorf("failed as %+v, want %q", u, c.want)
			}
		})
	}
}

func TestAWrongPasswordIsTurnedDownAndAnUnknownTokenEndsTheSession(t *testing.T) {
	f := newFake(t)
	b, _, _ := newBackend(f)
	b.SetLogin(email, "wrong")
	if st := b.Check(context.Background()); !st.Refused || st.Captcha {
		t.Errorf("status = %+v, want the login refused", st)
	}
	if _, err := b.client.Account(context.Background(), "stale"); err != errExpired {
		t.Errorf("Account on an unknown token = %v, want the session ended", err)
	}
}

func TestInspectNamesEveryLinkWithoutALogin(t *testing.T) {
	f := newFake(t)
	f.files["AB12CD34"] = File{Name: "file_1.zip", Size: 3 << 20, Status: "active"}
	f.files["EF56GH78"] = File{Name: "old.zip", Size: 1, Status: "deleted"}
	b, _, _ := newBackend(f)

	got := Resolver{Backend: b}.Inspect(context.Background(), []string{
		"https://icerbox.com/AB12CD34/file_1.zip",
		"https://example.com/x",
		"https://icerbox.com/EF56GH78",
		"https://icerbox.com/ZZ99ZZ99",
		"https://icerbox.com/AB12CD34",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "file_1.zip", Size: 3 << 20},
		{},
		{Availability: core.AvailOffline},
		{Availability: core.AvailOffline},
		{Availability: core.AvailOnline, Name: "file_1.zip", Size: 3 << 20},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}
