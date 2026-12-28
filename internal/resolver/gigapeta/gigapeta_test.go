package gigapeta

import (
	"context"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/gigapeta/gptest"
)

const (
	fileID   = "3a8c1f0b2d"
	login    = "jdoe"
	password = "hunter2"
)

var until = time.Date(2030, 3, 1, 12, 30, 0, 0, time.UTC)

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://gigapeta.com/dl/" + fileID, "https://gigapeta.com/dl/" + fileID},
		{"http://gigapeta.com/dl/" + fileID + "/", "https://gigapeta.com/dl/" + fileID},
		{"http://www.gigapeta.com/dl/" + fileID, "https://gigapeta.com/dl/" + fileID},
		{"https://GigaPeta.com/dl/" + fileID + "?lang=us", "https://gigapeta.com/dl/" + fileID},

		{"https://gigapeta.com/", ""},
		{"https://gigapeta.com/dl/", ""},
		{"https://gigapeta.com/premium/", ""},
		{"https://notgigapeta.com/dl/" + fileID, ""},
		{"ftp://gigapeta.com/dl/" + fileID, ""},
	}
	for _, c := range cases {
		got, ok := Normalize(c.in)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", c.in, got, ok, c.want)
		}
	}
}

func TestTheFilePageIsReadForItsNameAndSize(t *testing.T) {
	body, err := os.ReadFile("testdata/file.html")
	if err != nil {
		t.Fatal(err)
	}
	m := infoPattern.FindStringSubmatch(string(body))
	if m == nil {
		t.Fatal("the file page names no file")
	}
	if name := strings.TrimSpace(m[1]); name != "Field Recordings &amp; Notes.zip" {
		t.Errorf("name = %q", name)
	}
	if size := parseSize(m[2]); size != 366477312 {
		t.Errorf("size = %d, want 349.5 MiB", size)
	}
	gone, _ := os.ReadFile("testdata/gone.html")
	if !gonePattern.Match(gone) {
		t.Error("the 404 page does not read as gone")
	}
	wait, _ := os.ReadFile("testdata/wait.html")
	if d, ok := nextWait(string(wait)); !ok || d != time.Hour+12*time.Minute+30*time.Second {
		t.Errorf("nextWait = %v, %v; want 1 h 12 min 30 s", d, ok)
	}
}

type handoff struct {
	url    string
	conns  int
	relink func(context.Context) (string, error)
}

type fakeEngine struct {
	mu     sync.Mutex
	handed []handoff
	got    chan handoff
}

func (f *fakeEngine) Handover(_, url string, conns int, relink func(context.Context) (string, error)) {
	h := handoff{url, conns, relink}
	f.mu.Lock()
	f.handed = append(f.handed, h)
	f.mu.Unlock()
	f.got <- h
}

func (f *fakeEngine) Pause(string)        {}
func (f *fakeEngine) Resume(string)       {}
func (f *fakeEngine) Remove(string, bool) {}

func (f *fakeEngine) handoffs() []handoff {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.handed)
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

func (u *updates) last() core.Update {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.all) == 0 {
		return core.Update{}
	}
	return u.all[len(u.all)-1]
}

func (u *updates) list() []core.Update {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.all)
}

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

func awaitSettled(t *testing.T, ups *updates) core.Update {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if u := ups.last(); u.Status == core.StatusError {
			return u
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the download never settled: %+v", ups.list())
	return core.Update{}
}

func newServer(t *testing.T, acct gptest.Account) *gptest.Server {
	srv := gptest.New(t)
	srv.AddAccount(acct)
	return srv
}

func premium() gptest.Account {
	return gptest.Account{Login: login, Password: password, Premium: true, Until: until}
}

func newBackend(srv *gptest.Server) (*Backend, *fakeEngine, *updates) {
	eng := &fakeEngine{got: make(chan handoff, 4)}
	ups := &updates{}
	b := NewBackend(NewClient(srv.URL, srv.Client()), eng, ups.add)
	b.inspectPause = 0
	return b, eng, ups
}

func TestEveryLinkIsNamedSizedAndCheckedWithoutALogin(t *testing.T) {
	srv := gptest.New(t)
	live := srv.Add(fileID, gptest.File{Name: "Harbour Lights.mkv", Size: "1.5 GB"})
	b, _, _ := newBackend(srv)

	got := Resolver{Backend: b}.Inspect(context.Background(), []string{live, "https://gigapeta.com/dl/f00d", "https://example.com/dl/x"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Harbour Lights.mkv", Size: 1610612736},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}

func TestALinkIsClaimedOnlyWhileAPremiumLoginIsThere(t *testing.T) {
	srv := newServer(t, premium())
	b, _, _ := newBackend(srv)
	r := Resolver{Backend: b}
	link := "https://gigapeta.com/dl/" + fileID
	if r.Match(link) {
		t.Error("a link is claimed without a login")
	}
	b.SetLogin(login, password)
	if !r.Match(link) {
		t.Error("a link is not claimed with an unchecked login")
	}
	if st := b.Check(context.Background()); !st.Checked || !st.Premium || !st.Expiry.Equal(until) {
		t.Errorf("status = %+v, want premium until %v", st, until)
	}
	if !r.Match(link) || r.LoginHost() != Site {
		t.Error("a premium login does not claim the link at its own row")
	}
}

func TestABasicAccountIsCheckedAndLeavesTheLinksToTheFreeClient(t *testing.T) {
	srv := newServer(t, gptest.Account{Login: login, Password: password})
	b, _, _ := newBackend(srv)
	b.SetLogin(login, password)
	if st := b.Check(context.Background()); !st.Checked || st.Premium || st.Refused {
		t.Errorf("status = %+v, want a checked login without premium", st)
	}
	if b.Ready() {
		t.Error("a basic account still claims links")
	}
}

func TestAWrongPasswordIsTurnedDown(t *testing.T) {
	srv := newServer(t, premium())
	b, _, _ := newBackend(srv)
	b.SetLogin(login, "wrong")
	if st := b.Check(context.Background()); !st.Refused || !strings.Contains(st.Err, "turned the login down") {
		t.Errorf("status = %+v, want the login refused", st)
	}
}

func TestAPremiumDownloadTakesTheRedirectOnSixConnections(t *testing.T) {
	srv := newServer(t, premium())
	link := srv.Add(fileID, gptest.File{Name: "Harbour Lights.mkv", Size: "2.0 MB", Body: make([]byte, 2<<20)})
	b, eng, ups := newBackend(srv)
	b.SetLogin(login, password)

	b.Download("t1", link, nil, 8)
	h := awaitHandoff(t, eng)
	if h.url != srv.URL+"/files/"+fileID+"/Harbour%20Lights.mkv" || h.conns != conns {
		t.Errorf("handed on %s over %d connections, want the redirect over %d", h.url, h.conns, conns)
	}
	if !slices.ContainsFunc(ups.list(), func(u core.Update) bool { return u.Name == "Harbour Lights.mkv" && u.Size == 2<<20 }) {
		t.Errorf("the task never got the file page's name and size: %+v", ups.list())
	}
}

func TestAPremiumFilePageWithADownloadFormIsSent(t *testing.T) {
	srv := newServer(t, premium())
	srv.PremiumForm()
	link := srv.Add(fileID, gptest.File{Name: "a.bin", Size: "2.0 MB", Body: make([]byte, 64)})
	b, eng, _ := newBackend(srv)
	b.SetLogin(login, password)

	b.Download("t1", link, nil, 4)
	if h := awaitHandoff(t, eng); h.url != srv.URL+"/files/"+fileID+"/a.bin" {
		t.Errorf("handed on %s, want the form's redirect", h.url)
	}
}

func TestAnEndedSessionIsSignedInAgain(t *testing.T) {
	srv := newServer(t, premium())
	link := srv.Add(fileID, gptest.File{Name: "a.bin", Size: "1 KB", Body: make([]byte, 64)})
	b, eng, _ := newBackend(srv)
	b.SetLogin(login, password)
	b.Check(context.Background())
	srv.Forget()

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)
	signIns := 0
	for _, r := range srv.Requests() {
		if r == "POST /" {
			signIns++
		}
	}
	if signIns != 2 {
		t.Errorf("signed in %d times, want once more after the session ended", signIns)
	}
}

func TestAPremiumDownloadThatCannotGoAheadFailsWithItsCause(t *testing.T) {
	for _, c := range []struct {
		name string
		acct gptest.Account
		add  bool
		want core.Reason
	}{
		{name: "gone", acct: premium(), want: core.ReasonGone},
		{name: "basic account", acct: gptest.Account{Login: login, Password: password}, add: true, want: core.ReasonAuth},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := newServer(t, c.acct)
			link := "https://gigapeta.com/dl/" + fileID
			if c.add {
				link = srv.Add(fileID, gptest.File{Name: "a.bin", Size: "1 KB"})
			}
			b, eng, ups := newBackend(srv)
			b.SetLogin(login, password)

			b.Download("t1", link, nil, 1)
			if u := awaitSettled(t, ups); u.Reason != c.want {
				t.Errorf("settled as %+v, want %q", u, c.want)
			}
			if len(eng.handoffs()) > 0 {
				t.Error("a failed download reached the engine")
			}
		})
	}
}

type freeHarness struct {
	mu       sync.Mutex
	answers  []string
	captchas []hoster.Captcha
	slept    time.Duration
}

func (h *freeHarness) solve(_ context.Context, _ string, c hoster.Captcha) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.captchas = append(h.captchas, c)
	a := h.answers[0]
	if len(h.answers) > 1 {
		h.answers = h.answers[1:]
	}
	return a, nil
}

func (h *freeHarness) sleep(_ context.Context, d time.Duration) error {
	h.mu.Lock()
	h.slept += d
	h.mu.Unlock()
	return nil
}

func newFreeBackend(srv *gptest.Server, answers ...string) (*FreeBackend, *fakeEngine, *updates, *freeHarness) {
	eng := &fakeEngine{got: make(chan handoff, 4)}
	ups := &updates{}
	h := &freeHarness{answers: answers}
	b := NewFreeBackend(NewClient(srv.URL, srv.Client()), eng, ups.add)
	b.Solve, b.Sleep = h.solve, h.sleep
	return b, eng, ups, h
}

func TestAFreeDownloadAnswersTheImageCaptchaAndGoesOutOnOneConnection(t *testing.T) {
	srv := gptest.New(t)
	link := srv.Add(fileID, gptest.File{Name: "Harbour Lights.mkv", Size: "2.0 MB", Body: make([]byte, 64)})
	b, eng, _, h := newFreeBackend(srv, gptest.Answer)

	b.Download("t1", link, nil, 8)
	got := awaitHandoff(t, eng)
	if got.conns != 1 || got.url != srv.URL+"/files/"+fileID+"/Harbour%20Lights.mkv" {
		t.Errorf("handed on %s over %d connections, want the form's redirect over one", got.url, got.conns)
	}
	if len(h.captchas) != 1 || h.captchas[0].Kind != hoster.Image || string(h.captchas[0].Image) != string(gptest.Picture) {
		t.Errorf("captchas = %+v, want the picture the page draws", h.captchas)
	}
}

func TestAWrongAnswerIsAskedAgainOnAFreshPicture(t *testing.T) {
	srv := gptest.New(t)
	link := srv.Add(fileID, gptest.File{Name: "a.bin", Size: "1 KB", Body: make([]byte, 64)})
	b, eng, _, h := newFreeBackend(srv, "12ab", "111111", gptest.Answer)

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)
	if len(h.captchas) != 3 || srv.Captchas() != 3 {
		t.Errorf("asked %d captchas on %d pictures, want three of each", len(h.captchas), srv.Captchas())
	}
}

func TestTheWaitBetweenFreeDownloadsIsSatOutBeforeTheNextCaptcha(t *testing.T) {
	srv := gptest.New(t)
	srv.WaitNext("12 min. 30 sec.")
	link := srv.Add(fileID, gptest.File{Name: "a.bin", Size: "1 KB", Body: make([]byte, 64)})
	b, eng, _, h := newFreeBackend(srv, gptest.Answer)

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)
	if h.slept != 12*time.Minute+30*time.Second || len(h.captchas) != 2 {
		t.Errorf("slept %v after %d captchas, want the 12 min 30 s sat out and a fresh captcha", h.slept, len(h.captchas))
	}
}

func TestAFreeDownloadThatCannotGoAheadFailsWithItsCause(t *testing.T) {
	for _, c := range []struct {
		name    string
		file    *gptest.File
		threads bool
		answer  string
		want    core.Reason
	}{
		{name: "gone", want: core.ReasonGone},
		{name: "account only", file: &gptest.File{Name: "a.bin", Size: "1 KB", AccountOnly: true}, answer: gptest.Answer, want: core.ReasonAuth},
		{name: "wrong answer", file: &gptest.File{Name: "a.bin", Size: "1 KB"}, answer: "000000", want: core.ReasonCaptcha},
		{name: "busy address", file: &gptest.File{Name: "a.bin", Size: "1 KB"}, threads: true, answer: gptest.Answer, want: core.ReasonLimit},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := gptest.New(t)
			if c.threads {
				srv.Threads()
			}
			link := "https://gigapeta.com/dl/" + fileID
			if c.file != nil {
				link = srv.Add(fileID, *c.file)
			}
			b, eng, ups, _ := newFreeBackend(srv, c.answer)

			b.Download("t1", link, nil, 1)
			if u := awaitSettled(t, ups); u.Reason != c.want {
				t.Errorf("settled as %+v, want %q", u, c.want)
			}
			if len(eng.handoffs()) > 0 {
				t.Error("a failed download reached the engine")
			}
		})
	}
}

func TestTheFreeClientClaimsEveryFileLinkBelowTheDebridServices(t *testing.T) {
	r := FreeResolver{}
	if !r.Match("https://gigapeta.com/dl/"+fileID) || r.Match("https://gigapeta.com/premium/") {
		t.Error("the free client claims the wrong links")
	}
	if r.Info().Prio != 42 || (Resolver{}).Info().Prio != 60 {
		t.Errorf("prios = %d and %d, want 42 free and 60 premium", r.Info().Prio, (Resolver{}).Info().Prio)
	}
	res, err := r.Resolve(context.Background(), resolver.Request{URL: "http://www.gigapeta.com/dl/" + fileID})
	if err != nil || res.DirectURL != "https://gigapeta.com/dl/"+fileID || res.Connections != 1 {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
}

var _ ownlogin.Downloader = (*fakeEngine)(nil)

func TestTheDownloadFormStaysOnTheSite(t *testing.T) {
	c := NewClient("https://gigapeta.example", http.DefaultClient)
	const at = "https://gigapeta.example/dl/abc"
	for action, want := range map[string]string{
		"":                                 at,
		"/dl/abc?x=1":                      at + "?x=1",
		"http://gigapeta.example/dl/abc":   at,
		"https://other.example/dl/abc":     "",
		"http://gigapeta.example:81/dl/ab": "",
	} {
		if got, err := c.ownPage(at, action); got != want || (err == nil) != (want != "") {
			t.Errorf("ownPage(%q) = %q, %v; want %q", action, got, err, want)
		}
	}
}
