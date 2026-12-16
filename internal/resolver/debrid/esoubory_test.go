package debrid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// The bodies follow JDownloader's EsouboryCz.java and the live API: /list as
// it answers, and the refusals it sends with HTTP 400.

const (
	esouboryTestUser  = "knight@example.com"
	esouboryTestPass  = "s3cret-pass"
	esouboryTestToken = "test-token"
)

func esouboryAt(base string) *ESoubory {
	s := NewESoubory(esouboryTestUser, esouboryTestPass)
	s.base = base
	return s
}

// esouboryServer logs in with the test login and hands every call that
// carries the token to answer.
func esouboryServer(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		q := r.URL.Query()
		switch r.URL.Path {
		case "/login":
			if logins != nil {
				logins.Add(1)
			}
			if q.Get("email") != esouboryTestUser || q.Get("password") != esouboryTestPass {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":"login-failed","data":[]}`)
				return
			}
			_, _ = io.WriteString(w, `{"error":"","data":{"token":"`+esouboryTestToken+`"}}`)
			return
		case "/list":
			_, _ = io.WriteString(w, `{"error":"","data":{"list":"http:\/\/www.edisk.cz;https:\/\/webshare.cz;;not a url"}}`)
			return
		}
		if q.Get("token") != esouboryTestToken {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid-api-access","data":[]}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestESouboryUnlockLogsInOnceAndReturnsTheLink(t *testing.T) {
	const link = "https://webshare.cz/#/file/abc123/a-zip"
	var logins atomic.Int32
	srv := esouboryServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/filelink" || r.URL.Query().Get("url") != link {
			t.Errorf("unexpected request: %s url=%q", r.URL.Path, r.URL.Query().Get("url"))
		}
		_, _ = io.WriteString(w, `{"error":"","data":{"link":"https:\/\/dl.esoubory.cz\/d\/0f3e\/a.zip"}}`)
	})
	s := esouboryAt(srv.URL)

	for range 2 {
		got, err := s.Unlock(context.Background(), link)
		if err != nil {
			t.Fatalf("Unlock: %v", err)
		}
		if got.URL != "https://dl.esoubory.cz/d/0f3e/a.zip" {
			t.Errorf("Unlock = %+v, want the download link", got)
		}
	}
	if n := logins.Load(); n != 1 {
		t.Errorf("logged in %d times for two unlocks, want once", n)
	}
}

func TestESouboryLogsInAgainWhenTheTokenExpires(t *testing.T) {
	var logins, unlocks atomic.Int32
	srv := esouboryServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		if unlocks.Add(1) == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid-api-access","data":[]}`)
			return
		}
		_, _ = io.WriteString(w, `{"error":"","data":{"link":"https:\/\/dl.esoubory.cz\/d\/x"}}`)
	})

	got, err := esouboryAt(srv.URL).Unlock(context.Background(), "https://webshare.cz/#/file/abc123")
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://dl.esoubory.cz/d/x" || logins.Load() != 2 || unlocks.Load() != 2 {
		t.Errorf("Unlock = %+v after %d logins and %d unlocks, want one fresh login and one retry", got, logins.Load(), unlocks.Load())
	}
}

func TestESouboryUnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"no credit", `{"error":"not-enough-credits","data":[]}`, "no credit left"},
		{"dead link", `{"error":"invalid-file-url","data":[]}`, "link is probably dead"},
		{"not a file", `{"error":"invalid-file","data":[]}`, "does not take this as a file link"},
		{"unknown", `{"error":"server-busy","data":[]}`, "refused with server-busy"},
		{"no link", `{"error":"","data":{}}`, "no direct link returned"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := esouboryServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
			if !strings.Contains(c.body, `"error":""`) {
				w.WriteHeader(http.StatusBadRequest)
			}
			_, _ = io.WriteString(w, c.body)
		})
		_, err := esouboryAt(srv.URL).Unlock(context.Background(), "https://webshare.cz/#/file/abc123")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if strings.Contains(msg, esouboryTestPass) || strings.Contains(msg, esouboryTestToken) {
			t.Errorf("%s: a secret leaked into %q", c.name, msg)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestESouboryHostsReadsTheSitesOfTheList(t *testing.T) {
	srv := esouboryServer(t, nil, nil)

	hosts, err := esouboryAt(srv.URL).Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if !hosts["edisk.cz"] || !hosts["webshare.cz"] || len(hosts) != 2 {
		t.Errorf("Hosts = %v, want edisk.cz and webshare.cz", hosts)
	}
}

func TestESouboryAccountReadsCreditAsPremium(t *testing.T) {
	for body, want := range map[string]string{
		`{"error":"","data":{"credit":20480,"last_login":"2026-12-16 10:00:00"}}`: "premium",
		`{"error":"","data":{"credit":0,"last_login":"2026-12-16 10:00:00"}}`:     "free",
	} {
		srv := esouboryServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/accountinfo" {
				t.Errorf("unexpected request: %s", r.URL.Path)
			}
			_, _ = io.WriteString(w, body)
		})
		info, err := esouboryAt(srv.URL).Account(context.Background())
		if err != nil {
			t.Fatalf("Account: %v", err)
		}
		if info.Tier != want {
			t.Errorf("Account from %s = %+v, want %s", body, info, want)
		}
	}
}

func TestESouboryAuthenticateReportsARefusedLogin(t *testing.T) {
	srv := esouboryServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a call went out after a refused login: %s", r.URL.Path)
	})
	s := NewESoubory(esouboryTestUser, "wrong-password")
	s.base = srv.URL

	err := s.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "email or password was refused") {
		t.Fatalf("Authenticate = %v, want the refused login", err)
	}
	if strings.Contains(err.Error(), "wrong-password") {
		t.Error("the password leaked into the error")
	}
}

// The login travels in the query string, so a transport error must not quote
// the URL.
func TestESouboryTransportErrorsCarryNoSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	base := srv.URL
	srv.Close()

	err := esouboryAt(base).Authenticate(context.Background())
	if err == nil {
		t.Fatal("Authenticate succeeded against a closed server")
	}
	if strings.Contains(err.Error(), esouboryTestPass) || strings.Contains(err.Error(), "knight") {
		t.Errorf("a credential leaked into %q", err)
	}
}

func TestESouboryAuthenticateWithoutALoginAsksForOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a request went out without a login: %s", r.URL.Path)
	}))
	defer srv.Close()
	s := NewESoubory(esouboryTestUser, "")
	s.base = srv.URL

	if err := s.Authenticate(context.Background()); err == nil || !strings.Contains(err.Error(), "email and a password are required") {
		t.Fatalf("Authenticate = %v, want it to ask for both", err)
	}
}
