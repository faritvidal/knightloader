package upstore

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/upstore/ustest"
)

const (
	fileID   = "Qx7Rk2m"
	email    = "john@example.com"
	password = "hunter2"
)

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://upstore.net/" + fileID, "https://upstore.net/" + fileID},
		{"http://www.upstore.net/" + fileID + "/", "https://upstore.net/" + fileID},
		{"https://upsto.re/" + fileID, "https://upstore.net/" + fileID},
		{"https://upstore.net/" + fileID + "/holiday.mp4", "https://upstore.net/" + fileID},

		// The site's own pages, deeper paths and other sites are no files.
		{"https://upstore.net/premium", ""},
		{"https://upstore.net/account/login/", ""},
		{"https://upstore.net/", ""},
		{"https://upstore.net/" + fileID + "/a/b", ""},
		{"https://upstore.org/" + fileID, ""},
		{"ftp://upstore.net/" + fileID, ""},
	}
	for _, c := range cases {
		got, ok := Normalize(c.in)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", c.in, got, ok, c.want)
		}
	}
}

func premium() ustest.Account {
	return ustest.Account{Email: email, Password: password, Premium: true,
		Until: time.Date(2030, 3, 1, 0, 0, 0, 0, time.UTC), UsedGB: 5.5, DailyGB: 20}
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
	t.Fatalf("the task never settled: %+v", ups.list())
	return core.Update{}
}

func newBackend(srv *ustest.Server) (*Backend, *fakeEngine, *updates) {
	eng := &fakeEngine{got: make(chan handoff, 4)}
	ups := &updates{}
	b := NewBackend(NewClient(srv.URL, srv.Client()), eng, ups.add)
	b.inspectPause = 0
	return b, eng, ups
}

func TestTheLinkCollectorGetsNameSizeAndStateFromEachPage(t *testing.T) {
	srv := ustest.New(t)
	live := srv.Add(fileID, ustest.File{Name: "Holiday & Friends.mp4", Size: "61.25 MB"})
	b, _, _ := newBackend(srv)

	got := Resolver{Backend: b}.Inspect(context.Background(), []string{live, "https://upstore.net/Gone42", "https://example.com/x"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Holiday & Friends.mp4", Size: 64225280},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}

func TestALinkIsClaimedOnlyWhileAPremiumLoginIsThere(t *testing.T) {
	free := premium()
	free.Premium = false
	for _, c := range []struct {
		name string
		acct ustest.Account
		pass string
		want bool
	}{
		{"premium", premium(), password, true},
		{"free account", free, password, false},
		{"wrong password", premium(), "nope", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := ustest.New(t)
			srv.AddAccount(c.acct)
			b, _, _ := newBackend(srv)
			b.SetLogin(email, c.pass)
			b.Check(context.Background())
			if got := (Resolver{Backend: b}).Match("https://upstore.net/" + fileID); got != c.want {
				t.Errorf("Match = %v, want %v (status %+v)", got, c.want, b.Status())
			}
		})
	}
}

func TestTheAccountShowsThePlanAndTheDaysTraffic(t *testing.T) {
	eternal := premium()
	eternal.Premium, eternal.Eternal = false, true
	free := premium()
	free.Premium = false
	for _, c := range []struct {
		name    string
		acct    ustest.Account
		premium bool
		expiry  time.Time
		left    int64
	}{
		{"until a day", premium(), true, time.Date(2030, 3, 2, 0, 0, 0, 0, time.UTC), 14.5 * (1 << 30)},
		{"eternal", eternal, true, time.Time{}, 14.5 * (1 << 30)},
		{"free", free, false, time.Time{}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := ustest.New(t)
			srv.AddAccount(c.acct)
			b, _, _ := newBackend(srv)
			b.SetLogin(email, password)
			st := b.Check(context.Background())
			if !st.Checked || st.Refused || st.Premium != c.premium || !st.Expiry.Equal(c.expiry) || st.TrafficLeft != c.left {
				t.Errorf("status = %+v, want premium %v until %v with %d left", st, c.premium, c.expiry, c.left)
			}
			if c.premium && st.TrafficMax != 20<<30 {
				t.Errorf("traffic max = %d, want 20 GiB", st.TrafficMax)
			}
		})
	}
}

func TestAWrongPasswordTurnsTheLoginDown(t *testing.T) {
	srv := ustest.New(t)
	srv.AddAccount(premium())
	b, _, _ := newBackend(srv)
	b.SetLogin(email, "nope")
	st := b.Check(context.Background())
	if !st.Refused || st.Captcha || !strings.Contains(st.Err, "email address and password") {
		t.Errorf("status = %+v, want the login turned down", st)
	}
}

func TestTheSignInsPictureCaptchaGoesToSolve(t *testing.T) {
	srv := ustest.New(t)
	srv.AddAccount(premium())
	srv.LoginCaptcha()
	b, _, _ := newBackend(srv)
	var asked []hoster.Captcha
	b.Solve = func(_ context.Context, taskID string, c hoster.Captcha) (string, error) {
		if taskID != "" {
			t.Errorf("the sign-in's captcha was asked for task %q", taskID)
		}
		asked = append(asked, c)
		return ustest.LoginAnswer, nil
	}
	b.SetLogin(email, password)
	st := b.Check(context.Background())
	if !st.Premium || st.Refused {
		t.Errorf("status = %+v, want a premium login", st)
	}
	if len(asked) != 1 || asked[0].Kind != hoster.Image || string(asked[0].Image) != ustest.Picture {
		t.Errorf("asked %+v, want the sign-in's picture once", asked)
	}
}

func TestASignInCaptchaNobodyAnswersLeavesTheLoginWaitingForTheUser(t *testing.T) {
	srv := ustest.New(t)
	srv.AddAccount(premium())
	srv.LoginCaptcha()
	b, _, _ := newBackend(srv)
	b.Solve = func(context.Context, string, hoster.Captcha) (string, error) { return "", errors.New("no solver") }
	b.SetLogin(email, password)
	if st := b.Check(context.Background()); !st.Refused || !st.Captcha {
		t.Errorf("status = %+v, want a refusal that waits for a captcha", st)
	}
}

func TestAPremiumDownloadFollowsTheRedirectToTheFile(t *testing.T) {
	srv := ustest.New(t)
	acct := premium()
	acct.Direct = true
	srv.AddAccount(acct)
	link := srv.Add(fileID, ustest.File{Name: "talk.mkv", Size: "1.5 GB"})
	b, eng, ups := newBackend(srv)
	b.SetLogin(email, password)

	b.Download("t1", link, nil, 8)
	h := awaitHandoff(t, eng)
	if h.url != srv.Link(fileID) || h.conns != 8 {
		t.Errorf("handed on %s over %d connections, want the redirect over 8", h.url, h.conns)
	}
	if !slices.ContainsFunc(ups.list(), func(u core.Update) bool { return u.Name == "talk.mkv" && u.Size == 1610612736 }) {
		t.Errorf("the task never got the page's name and size: %+v", ups.list())
	}
}

func TestAPremiumDownloadAsksForTheLinkWhenThePageDoesNotRedirect(t *testing.T) {
	srv := ustest.New(t)
	srv.AddAccount(premium())
	link := srv.Add(fileID, ustest.File{Name: "talk.mkv", Size: "1.5 GB"})
	b, eng, _ := newBackend(srv)
	b.SetLogin(email, password)

	b.Download("t1", link, nil, 4)
	if h := awaitHandoff(t, eng); h.url != srv.Link(fileID) {
		t.Errorf("handed on %s, want the link /load/premium/ gave", h.url)
	}
}

func TestASessionUpstoreForgotIsSignedInAgain(t *testing.T) {
	srv := ustest.New(t)
	srv.AddAccount(premium())
	link := srv.Add(fileID, ustest.File{Name: "talk.mkv", Size: "1.5 GB"})
	b, eng, _ := newBackend(srv)
	b.SetLogin(email, password)
	b.Check(context.Background())
	srv.SignOut()

	b.Download("t1", link, nil, 4)
	awaitHandoff(t, eng)
	if srv.SignIns() != 2 {
		t.Errorf("signed in %d times, want once more after the session ended", srv.SignIns())
	}
}

func TestADailyLimitFailsTheDownloadAndBenchesTheLogin(t *testing.T) {
	srv := ustest.New(t)
	acct := premium()
	acct.LimitReached = true
	srv.AddAccount(acct)
	link := srv.Add(fileID, ustest.File{Name: "talk.mkv", Size: "1.5 GB"})
	b, eng, ups := newBackend(srv)
	b.SetLogin(email, password)

	b.Download("t1", link, nil, 4)
	if u := awaitSettled(t, ups); u.Reason != core.ReasonLimit {
		t.Errorf("settled as %+v, want the limit", u)
	}
	if b.Ready() || len(eng.handoffs()) > 0 {
		t.Error("a login without traffic stayed in routing or reached the engine")
	}
}

func TestAGoneFileFailsAsGone(t *testing.T) {
	srv := ustest.New(t)
	srv.AddAccount(premium())
	b, _, ups := newBackend(srv)
	b.SetLogin(email, password)

	b.Download("t1", "https://upstore.net/Gone42", nil, 4)
	if u := awaitSettled(t, ups); u.Reason != core.ReasonGone {
		t.Errorf("settled as %+v, want gone", u)
	}
}

func TestPlanEndsAreReadInBothForms(t *testing.T) {
	for in, want := range map[string]time.Time{
		"premium till 3/1/30":          time.Date(2030, 3, 2, 0, 0, 0, 0, time.UTC),
		"Premium till March 1, 2030":   time.Date(2030, 3, 2, 0, 0, 0, 0, time.UTC),
		"premium till Mar. 1 , 2030":   time.Date(2030, 3, 2, 0, 0, 0, 0, time.UTC),
		"premium till sometime, maybe": {},
	} {
		got, _ := premiumTill(in)
		if !got.Equal(want) {
			t.Errorf("premiumTill(%q) = %v, want %v", in, got, want)
		}
	}
}
