package webshare

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/webshare/wstest"
)

const user = "fox"

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://webshare.cz/#/file/k81dc2FO5u/linux-domena.pdf": "https://webshare.cz/#/file/k81dc2FO5u",
		"https://webshare.cz/#/file/k81dc2FO5u":                  "https://webshare.cz/#/file/k81dc2FO5u",
		"http://en.webshare.cz/#/file/k81dc2FO5u/":               "https://webshare.cz/#/file/k81dc2FO5u",
		"https://webshare.cz/file/k81dc2FO5u/linux-domena.pdf":   "https://webshare.cz/#/file/k81dc2FO5u",
		"https://www.webshare.cz/k81dc2FO5u":                     "https://webshare.cz/#/file/k81dc2FO5u",
	} {
		got, ok := Normalize(raw)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
		if !(FreeResolver{}).Match(raw) {
			t.Errorf("the free client does not claim %q", raw)
		}
	}
	for _, raw := range []string{
		"https://webshare.cz/",
		"https://webshare.cz/#/search/linux",
		"https://webshare.cz/short",
		"https://notwebshare.cz/#/file/k81dc2FO5u",
		"https://webshare.io/#/file/k81dc2FO5u",
	} {
		if _, ok := Normalize(raw); ok {
			t.Errorf("Normalize(%q) claimed it", raw)
		}
	}
}

func TestMD5CryptMatchesTheSystemCrypt(t *testing.T) {
	// Both written by openssl passwd -1.
	for _, c := range []struct{ password, salt, want string }{
		{"password", "3azHgidD", "$1$3azHgidD$SrJPt7B.9rekpmwJwtON31"},
		{"hunter2", "$1$saltsalt$", "$1$saltsalt$ZliGyAN3DciDHEkDboonh/"},
	} {
		if got := md5Crypt(c.password, c.salt); got != c.want {
			t.Errorf("md5Crypt(%q, %q) = %q, want %q", c.password, c.salt, got, c.want)
		}
	}
}

type handoff struct {
	url    string
	conns  int
	relink func(context.Context) (string, error)
}

type fakeEngine struct {
	got chan handoff
}

func (f *fakeEngine) Handover(_, url string, conns int, relink func(context.Context) (string, error)) {
	f.got <- handoff{url, conns, relink}
}

func (f *fakeEngine) Pause(string)        {}
func (f *fakeEngine) Resume(string)       {}
func (f *fakeEngine) Remove(string, bool) {}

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

func awaitFailure(t *testing.T, ups *updates) core.Update {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if all := ups.list(); len(all) > 0 && all[len(all)-1].Status == core.StatusError {
			return all[len(all)-1]
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the task never failed: %+v", ups.list())
	return core.Update{}
}

func fetch(t *testing.T, srv *wstest.Server, url string) []byte {
	t.Helper()
	resp, err := srv.Client().Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return body
}

func TestAVIPLoginSignsInWithTheCryptedPasswordAndDownloadsOnItsSession(t *testing.T) {
	srv := wstest.New(t)
	srv.SetAccount(wstest.Account{User: user, VIPDays: 30})
	body := bytes.Repeat([]byte("quantal "), 2048)
	link := srv.Add("xsxy0Io3Qg", wstest.File{Name: "ubuntu-12.10.iso", Body: body})
	eng := &fakeEngine{got: make(chan handoff, 2)}
	ups := &updates{}
	b := NewBackend(NewClient(srv.URL, srv.Client()), eng, ups.add)
	b.SetLogin(user, wstest.Password)

	if st := b.Check(context.Background()); !st.Checked || st.Refused || !st.Premium || st.Expiry.Before(time.Now().AddDate(0, 0, 29)) {
		t.Fatalf("status = %+v, want thirty days of VIP", st)
	}
	if !(Resolver{Backend: b}).Match(link) {
		t.Error("the VIP client does not claim a link with the login checked")
	}
	b.Download("t1", link, nil, 4)
	got := awaitHandoff(t, eng)
	if !strings.Contains(got.url, "/dl/vip/") || !bytes.Equal(fetch(t, srv, got.url), body) {
		t.Errorf("handed on %s, want the VIP link to the file", got.url)
	}
	if !slices.ContainsFunc(ups.list(), func(u core.Update) bool { return u.Name == "ubuntu-12.10.iso" && u.Size == int64(len(body)) }) {
		t.Errorf("the task was never named: %+v", ups.list())
	}
	if srv.Logins() != 1 {
		t.Errorf("signed in %d times, want the session of the check reused", srv.Logins())
	}
}

func TestAnEndedSessionIsSignedInAgain(t *testing.T) {
	srv := wstest.New(t)
	srv.SetAccount(wstest.Account{User: user, VIPDays: 3})
	b := NewBackend(NewClient(srv.URL, srv.Client()), &fakeEngine{}, (&updates{}).add)
	b.SetLogin(user, wstest.Password)
	b.Check(context.Background())
	srv.Forget()
	if st := b.Check(context.Background()); !st.Premium || st.Refused {
		t.Errorf("status = %+v, want the login signed in afresh", st)
	}
	if srv.Logins() != 2 {
		t.Errorf("signed in %d times, want twice", srv.Logins())
	}
}

func TestTheAccountIsReadAsWebshareTellsIt(t *testing.T) {
	cases := []struct {
		name    string
		acct    wstest.Account
		premium bool
		left    int64
	}{
		{"credits count as traffic", wstest.Account{User: user, Credits: 50}, true, 500 << 20},
		{"no VIP and no credits is free", wstest.Account{User: user}, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := wstest.New(t)
			srv.SetAccount(c.acct)
			b := NewBackend(NewClient(srv.URL, srv.Client()), &fakeEngine{}, (&updates{}).add)
			b.SetLogin(user, wstest.Password)
			st := b.Check(context.Background())
			if st.Premium != c.premium || st.TrafficLeft != c.left || !st.TrafficKnown {
				t.Errorf("status = %+v, want premium %v with %d left", st, c.premium, c.left)
			}
		})
	}
}

func TestAWrongPasswordIsTurnedDownAsTheLogin(t *testing.T) {
	srv := wstest.New(t)
	srv.SetAccount(wstest.Account{User: user, VIPDays: 3})
	b := NewBackend(NewClient(srv.URL, srv.Client()), &fakeEngine{}, (&updates{}).add)
	b.SetLogin(user, "wrong")
	if st := b.Check(context.Background()); !st.Refused || !strings.Contains(st.Err, "turned the login down") {
		t.Errorf("status = %+v, want the login refused", st)
	}
	b.SetLogin("nobody", wstest.Password)
	if st := b.Check(context.Background()); !st.Refused {
		t.Errorf("status = %+v, want an unknown user refused", st)
	}
}

func TestAFreeDownloadTakesTheLinkWithoutASessionOverOneConnection(t *testing.T) {
	srv := wstest.New(t)
	link := srv.Add("k81dc2FO5u", wstest.File{Name: "linux-domena.pdf", Body: []byte("%PDF-1.4")})
	eng := &fakeEngine{got: make(chan handoff, 2)}
	b := NewFreeBackend(NewClient(srv.URL, srv.Client()), eng, (&updates{}).add)

	b.Download("t1", link, nil, 8)
	got := awaitHandoff(t, eng)
	if got.conns != 1 || !strings.Contains(got.url, "/dl/free/") || string(fetch(t, srv, got.url)) != "%PDF-1.4" {
		t.Errorf("handed on %s for %d connections, want the free link over one", got.url, got.conns)
	}
	if calls := srv.Calls(); !slices.Equal(calls, []string{"file_link"}) {
		t.Errorf("asked %v, want only the link", calls)
	}
}

func TestAFreeDownloadFailsWithItsCause(t *testing.T) {
	srv := wstest.New(t)
	srv.Add("lockedFile", wstest.File{Name: "secret.rar", Body: []byte("x"), Locked: true})
	for link, want := range map[string]core.Reason{
		"https://webshare.cz/#/file/missingOne": core.ReasonGone,
		"https://webshare.cz/#/file/lockedFile": core.ReasonUnsupported,
	} {
		ups := &updates{}
		b := NewFreeBackend(NewClient(srv.URL, srv.Client()), &fakeEngine{}, ups.add)
		b.Download("t1", link, nil, 1)
		if u := awaitFailure(t, ups); u.Reason != want {
			t.Errorf("%s failed as %+v, want %q", link, u, want)
		}
	}
}

func TestEveryLinkIsNamedWithoutALogin(t *testing.T) {
	srv := wstest.New(t)
	srv.Add("k81dc2FO5u", wstest.File{Name: "linux-domena.pdf", Body: make([]byte, 117)})
	srv.Add("lockedFile", wstest.File{Name: "secret.rar", Body: []byte("x"), Locked: true})
	b := NewBackend(NewClient(srv.URL, srv.Client()), &fakeEngine{}, (&updates{}).add)
	b.inspectPause = 0

	got := Resolver{Backend: b}.Inspect(context.Background(), []string{
		"https://webshare.cz/#/file/k81dc2FO5u/linux-domena.pdf",
		"https://webshare.cz/#/file/missingOne",
		"https://example.com/file.zip",
		"https://webshare.cz/#/file/lockedFile",
		"https://webshare.cz/file/k81dc2FO5u",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "linux-domena.pdf", Size: 117},
		{Availability: core.AvailOffline},
		{},
		{Availability: core.AvailOnline},
		{Availability: core.AvailOnline, Name: "linux-domena.pdf", Size: 117},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if n := len(srv.Calls()); n != 3 {
		t.Errorf("asked %d times, want each file once", n)
	}
}
