package debrid

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The login page and the host list are what tb7.pl serves today; the panel
// pages carry the fragments JDownloader's Tb7AndXt7PlCORE.java matches.

const (
	tb7TestUser = "knight"
	tb7TestPass = "s3cret-pass"
)

const tb7Menu = `<div id="menu"><a href="/mojekonto">Moje konto</a> <a href="/?wyloguj" title="wyloguj">wyloguj</a></div>`

const tb7AccountPage = `<html><body>` + tb7Menu + `
<div>Konto premium ważne do: <b>21.03.2027 / 18:45</b></div>
<div>Pozostały Limit Premium do wykorzystania: <b>12,5 GB</b></div>
<div>Limity:<br />twojplik.pl: <b>Bez limitu</b> | </div>
</body></html>`

// tb7Server plays the panel: /login sets the session for the test login,
// and every page under /mojekonto goes to answer while the session holds.
func tb7Server(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/login" && r.Method == http.MethodGet:
			http.SetCookie(w, &http.Cookie{Name: "PHPSESSID", Value: "guest"})
			_, _ = io.WriteString(w, `<form id="login-form" class="F3" action="" method="post"><input type="text" name="login" /></form>`)
		case r.URL.Path == "/login":
			if c, err := r.Cookie("PHPSESSID"); err != nil || c.Value != "guest" {
				t.Error("the login was posted without the cookie from the form page")
			}
			if logins != nil {
				logins.Add(1)
			}
			if r.PostFormValue("login") != tb7TestUser || r.PostFormValue("password") != tb7TestPass {
				_, _ = io.WriteString(w, `<script>message(' Weryfikacja reCAPTCHA nie powiodła się. Spróbuj zalogować się jeszcze raz. ');</script>`)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "PHPSESSID", Value: "member"})
			_, _ = io.WriteString(w, tb7Menu)
		case r.URL.Path == "/jdhostingi.txt":
			answer(w, r)
		default:
			if c, err := r.Cookie("PHPSESSID"); err != nil || c.Value != "member" {
				_, _ = io.WriteString(w, `<html><a href="login">zaloguj</a></html>`)
				return
			}
			answer(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func tb7At(base string) *Tb7 {
	c := NewXt7(tb7TestUser, tb7TestPass)
	c.base = base
	return c
}

func TestTb7SitesShareOneClient(t *testing.T) {
	for _, c := range []struct {
		svc             *Tb7
		id, label, base string
	}{
		{NewTb7("u", "p"), "tb7", "tb7.pl", "https://tb7.pl"},
		{NewXt7("u", "p"), "xt7", "xt7.pl", "https://xt7.pl"},
		{NewGb7("u", "p"), "gb7", "gb7.pl", "https://gb7.pl"},
	} {
		if c.svc.ID() != c.id || c.svc.Label() != c.label || c.svc.base != c.base {
			t.Errorf("%s = %s, %s at %s", c.id, c.svc.ID(), c.svc.Label(), c.svc.base)
		}
	}
}

func TestTb7UnlockFillsTheDownloadFormInTwoSteps(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	var logins, steps atomic.Int32
	srv := tb7Server(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mojekonto/sciagaj" || r.Method != http.MethodPost {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		steps.Add(1)
		switch r.PostFormValue("step") {
		case "1":
			if r.PostFormValue("content") != link {
				t.Errorf("content = %q, want the hoster link", r.PostFormValue("content"))
			}
			_, _ = io.WriteString(w, tb7Menu+`<form><input type="checkbox" name="0" checked> a.zip</form>`)
		case "2":
			if r.PostFormValue("0") != "on" {
				t.Errorf("step 2 did not confirm the link: %v", r.PostForm)
			}
			_, _ = io.WriteString(w, tb7Menu+`<table><tr><td>a.zip</td><td><a class="btn" href="https://dl3.xt7.pl/sciagaj/9f8e7d?x=1&amp;y=2" target="_blank"> Pobierz </a></td></tr></table>`)
		}
	})
	c := tb7At(srv.URL)

	for range 2 {
		got, err := c.Unlock(context.Background(), link)
		if err != nil {
			t.Fatalf("Unlock: %v", err)
		}
		if got.URL != "https://dl3.xt7.pl/sciagaj/9f8e7d?x=1&y=2" {
			t.Errorf("Unlock = %+v", got)
		}
	}
	if logins.Load() != 1 || steps.Load() != 4 {
		t.Errorf("%d logins and %d form steps for two unlocks, want one login and four steps", logins.Load(), steps.Load())
	}
}

func TestTb7LogsInAgainWhenTheSessionEnds(t *testing.T) {
	var logins atomic.Int32
	srv := tb7Server(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, tb7AccountPage)
	})
	c := tb7At(srv.URL)
	if err := c.Authenticate(context.Background()); err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	// The server forgets the session while the client still holds it.
	at, _ := url.Parse(srv.URL)
	c.hc.Jar.SetCookies(at, []*http.Cookie{{Name: "PHPSESSID", Value: "expired"}})

	if _, err := c.Account(context.Background()); err != nil {
		t.Fatalf("Account: %v", err)
	}
	if n := logins.Load(); n != 2 {
		t.Errorf("logged in %d times, want a second login after the session ended", n)
	}
}

func TestTb7UnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name, redirect, body, want string
	}{
		{"limit", "", tb7Menu + `<div class="error">Wymagane dodatkowe 1520.5 MB limitu</div>`, "1520.5 MB more are needed"},
		{"no traffic", "/notransfer", "", "no traffic is left"},
		{"hoster down", "/serviceunavailable", "", "hoster is unavailable right now"},
		{"hoster unreachable", "/connecterror", "", "hoster could not be reached"},
		{"login", "/invaliduserpass", "", "username or password was refused"},
		{"no link", "", tb7Menu + `<table></table>`, "no direct link returned"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := tb7Server(t, nil, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case c.redirect != "" && r.URL.Path == "/mojekonto/sciagaj":
				http.Redirect(w, r, "/blad"+c.redirect, http.StatusFound)
			case c.redirect != "":
				_, _ = io.WriteString(w, `<p>Błąd</p>`)
			case r.PostFormValue("step") == "1":
				_, _ = io.WriteString(w, tb7Menu)
			default:
				_, _ = io.WriteString(w, c.body)
			}
		})
		_, err := tb7At(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.HasPrefix(msg, "xt7 /mojekonto/sciagaj: ") || !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestTb7HostsReadsTheListForDownloadManagers(t *testing.T) {
	srv := tb7Server(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ddownload.com\nk2s.cc\nTwojPlik.pl\ntwojplik.pl\r\nwrzuta.net\n\n")
	})

	hosts, err := tb7At(srv.URL).Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 4 || !hosts["twojplik.pl"] || !hosts["wrzuta.net"] || !hosts["k2s.cc"] {
		t.Errorf("Hosts = %v", hosts)
	}
}

func TestTb7AccountReadsTheExpiryAndTheTrafficLeft(t *testing.T) {
	page := strings.Replace(tb7AccountPage, "twojplik.pl: <b>Bez limitu</b> | ", "", 1)
	srv := tb7Server(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mojekonto" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, page)
	})

	info, err := tb7At(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if want := time.Date(2027, 3, 21, 18, 45, 0, 0, time.UTC); info.Tier != "premium" || !info.ExpiresAt.Equal(want) {
		t.Errorf("Account = %+v, want premium until %v", info, want)
	}
	if info.Traffic.LimitBytes != 12.5*(1<<30) || info.Traffic.Unlimited {
		t.Errorf("Traffic = %+v, want 12.5 GiB left", info.Traffic)
	}
}

func TestTb7AccountWithAnUnlimitedHosterReadsUnlimited(t *testing.T) {
	srv := tb7Server(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, tb7AccountPage)
	})

	info, err := tb7At(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if !info.Traffic.Unlimited {
		t.Errorf("Traffic = %+v, want unlimited", info.Traffic)
	}
}

func TestTb7AccountWithoutAnExpiryReadsFree(t *testing.T) {
	srv := tb7Server(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, tb7Menu+`<div>Konto premium: <b>nieaktywne</b></div>`)
	})

	info, err := tb7At(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "free" || !info.ExpiresAt.IsZero() {
		t.Errorf("Account = %+v, want free", info)
	}
}

func TestTb7AuthenticateReportsARefusedLogin(t *testing.T) {
	srv := tb7Server(t, nil, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("a call went out after a refused login: %s", r.URL.Path)
	})
	c := NewTb7(tb7TestUser, "wrong-password")
	c.base = srv.URL

	err := c.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "tb7 /login: the username or password was refused") {
		t.Fatalf("Authenticate = %v, want the refused login", err)
	}
	if strings.Contains(err.Error(), "wrong-password") {
		t.Error("the password leaked into the error")
	}
	if _, err := c.Unlock(context.Background(), "https://1fichier.com/?abc"); err == nil {
		t.Error("Unlock succeeded with a refused login")
	}
}

func TestTb7UnlocksOfTwoLinksDoNotMix(t *testing.T) {
	var asked atomic.Value
	srv := tb7Server(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.PostFormValue("step") == "1" {
			asked.Store(r.PostFormValue("content"))
			time.Sleep(20 * time.Millisecond)
			_, _ = io.WriteString(w, tb7Menu)
			return
		}
		_, _ = io.WriteString(w, tb7Menu+`<a class="btn" href="`+asked.Load().(string)+`" target="_blank"> Pobierz </a>`)
	})
	c := tb7At(srv.URL)
	var wg sync.WaitGroup
	for i := range 4 {
		link := fmt.Sprintf("https://hoster.example/file/%d", i)
		wg.Go(func() {
			if got, err := c.Unlock(t.Context(), link); err != nil || got.URL != link {
				t.Errorf("Unlock(%s) = %+v, %v", link, got, err)
			}
		})
	}
	wg.Wait()
}
