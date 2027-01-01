package xfs_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

var membersSite = &xfs.Site{ID: "members", Name: "Members", Host: "example.net", OwnLogin: true, MembersOnly: true, FreeConns: 1, PremiumConns: 4}

// membersServer holds one file behind its sign-in page and knows a free
// account.
func membersServer(t *testing.T) (srv *xfstest.Server, link string) {
	srv = xfstest.New(t, membersSite.Host, nil)
	srv.MembersOnly()
	srv.AddAccount("fox", xfstest.Account{Password: "badger"})
	return srv, srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "Fantastic Mr Fox.mkv", Body: make([]byte, 700<<10)})
}

func look(b *xfs.Backend, link string) resolver.LinkInfo {
	return xfs.Resolver{Site: membersSite, Client: b.Client(), Look: b.Look}.Inspect(context.Background(), []string{link})[0]
}

var foxInfo = resolver.LinkInfo{Availability: core.AvailOnline, Name: "Fantastic Mr Fox.mkv", Size: 700 << 10}

func TestAMembersOnlySiteNamesAndSizesItsLinksOnAFreeLogin(t *testing.T) {
	srv, link := membersServer(t)
	b, _, h := newBackendFor(membersSite, srv)
	h.user, h.pass = "fox", "badger"
	b.CheckLogin(context.Background(), true)

	if got := look(b, link); got != foxInfo {
		t.Errorf("Inspect = %+v, want %+v", got, foxInfo)
	}
	if got := look(b, "https://example.net/g0n3g0n3g0n3"); got.Availability != core.AvailOffline {
		t.Errorf("Inspect of a deleted file = %+v, want it offline", got)
	}
}

func TestAMembersOnlySitesLinksAreCheckedOnTheSessionKeptFromBeforeARestart(t *testing.T) {
	srv, link := membersServer(t)
	b, _, h := newBackendFor(membersSite, srv)
	h.user, h.pass = "fox", "badger"
	b.LoadSession = func() xfs.Kept { return xfs.Kept{Cookies: srv.SignedIn("fox")} }

	if got := look(b, link); got != foxInfo {
		t.Errorf("Inspect = %+v, want %+v", got, foxInfo)
	}
	if n := srv.SignIns(); n != 0 {
		t.Errorf("%d sign-ins, want the kept session used", n)
	}
}

func TestAMembersOnlySitesLinksGetNoOpinionWithoutASession(t *testing.T) {
	srv, link := membersServer(t)
	b, _, h := newBackendFor(membersSite, srv)
	if got := look(b, link); got != (resolver.LinkInfo{}) {
		t.Errorf("Inspect without a login = %+v, want no opinion", got)
	}
	if got := srv.Requests(); len(got) != 0 {
		t.Errorf("the check without a login asked the site %v", got)
	}

	h.user, h.pass = "fox", "badger"
	b.CheckLogin(context.Background(), true)
	srv.EndSessions()
	for range 2 {
		if got := look(b, link); got != (resolver.LinkInfo{}) {
			t.Errorf("Inspect on an ended session = %+v, want no opinion", got)
		}
	}
	if n := srv.SignIns(); n != 1 {
		t.Errorf("%d sign-ins, want none for a link check", n)
	}
}

func TestAFreeLoginDownloadsFromAMembersOnlySiteWithTheFreeButton(t *testing.T) {
	srv, link := membersServer(t)
	srv.Captcha(xfstest.Turnstile)
	b, eng, h := newBackendFor(membersSite, srv)
	h.user, h.pass = "fox", "badger"

	b.Download("t1", link, nil, 8)
	if got := awaitHandoff(t, eng); !strings.HasPrefix(got.url, srv.URL+"/d/k3m9x2p7q1ab/") || got.conns != 1 {
		t.Errorf("handed on %+v, want the file over the free connection", got)
	}
	first := srv.Posts()[0]
	if first.Get("method_free") == "" || first.Has("method_premium") {
		t.Errorf("the first form went in as %v, want the free button pressed", first)
	}
	if len(h.captchas) != 1 {
		t.Errorf("captchas asked %+v, want the free download's", h.captchas)
	}
}

func TestAPremiumLoginDownloadsFromAMembersOnlySiteWithoutTheFreePagesCaptcha(t *testing.T) {
	srv, link := membersServer(t)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: 1000})
	srv.Captcha(xfstest.Turnstile)
	b, eng, h := newBackendFor(membersSite, srv)
	h.user, h.pass = "fox", "badger"
	b.CheckLogin(context.Background(), true)

	b.Download("t1", link, nil, 8)
	if got := awaitHandoff(t, eng); got.conns != 4 || len(h.captchas) != 0 {
		t.Errorf("handed on %+v after the captchas %+v, want the premium connections and no captcha", got, h.captchas)
	}
}

func TestAFreeDownloadSignsInAgainOnceItsSessionHasEnded(t *testing.T) {
	srv, link := membersServer(t)
	b, eng, h := newBackendFor(membersSite, srv)
	h.user, h.pass = "fox", "badger"
	b.CheckLogin(context.Background(), true)
	srv.EndSessions()

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)
	if n := srv.SignIns(); n != 2 {
		t.Errorf("%d sign-ins, want one more for the ended session", n)
	}
}

func TestAFreeDownloadFailsWhenANewSessionEndsToo(t *testing.T) {
	srv, link := membersServer(t)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/k3m9x2p7q1ab") {
			srv.EndSessions()
		}
		srv.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)
	_, eng, h := newBackendFor(membersSite, srv)
	b := xfs.NewBackend(xfs.NewClient(membersSite, front.URL, front.Client()), eng, h.add)
	b.Login = func() (string, string, bool) { return "fox", "badger", true }

	b.Download("t1", link, nil, 1)
	u := awaitFailure(t, h)
	if u.Reason != core.ReasonAuth || !strings.Contains(u.Err, xfs.ErrSignInFailed.Error()) {
		t.Errorf("failed with %+v, want the sign-in named", u)
	}
	if n := srv.SignIns(); n != 2 {
		t.Errorf("%d sign-ins, want a single retry", n)
	}
}

func TestADownloadFromAMembersOnlySiteWithoutALoginSaysItNeedsOne(t *testing.T) {
	srv, link := membersServer(t)
	b, _, h := newBackendFor(membersSite, srv)

	b.Download("t1", link, nil, 1)
	u := awaitFailure(t, h)
	if u.Reason != core.ReasonAuth || !strings.Contains(u.Err, xfs.ErrNoLogin.Error()) {
		t.Errorf("failed with %+v, want the missing login named", u)
	}
	if slices.ContainsFunc(srv.Requests(), func(r string) bool { return strings.Contains(r, "k3m9x2p7q1ab") }) {
		t.Error("the file page was asked for without a login")
	}
}
