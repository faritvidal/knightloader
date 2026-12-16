package debrid

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The refusals and /services are shaped like the live API's answers; the
// other bodies carry the fields JDownloader's RapidsPl.java reads.

const (
	rapidsTestUser  = "knight"
	rapidsTestPass  = "s3cret-pass"
	rapidsTestToken = "eyJ0eXAi.test"
)

func rapidsAt(base string) *Rapids {
	r := NewRapids(rapidsTestUser, rapidsTestPass)
	r.base = base
	r.pollEvery = time.Millisecond
	return r
}

// rapidsServer serves /auth/login for the test login and /services to
// anyone, and hands every call with the test token to answer.
func rapidsServer(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/auth/login":
			if logins != nil {
				logins.Add(1)
			}
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["username"] != rapidsTestUser || body["password"] != rapidsTestPass {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"code":2038,"message":"Invalid credentials"}`)
				return
			}
			_, _ = io.WriteString(w, `{"access_token":"`+rapidsTestToken+`","token_type":"bearer"}`)
			return
		case "/services":
			_, _ = io.WriteString(w, `{"data":[
				{"name":"alfafile","is_active":true,"domains":["alfafile.net"]},
				{"name":"chomikuj","is_active":false,"domains":["chomikuj.pl"]},
				{"name":"rapidgator","is_active":true,"domains":["rapidgator.net","www.rg.to"]}]}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+rapidsTestToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"message":"TOKEN_EXPIRED"}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func rapidsFile(code, percent int, download string) string {
	return `{"data":[{"file":{"status":{"code":` + strconv.Itoa(code) + `,"percentages":` + strconv.Itoa(percent) + `},"download":"` + download + `"}}]}`
}

func TestRapidsUnlockAsksUntilTheFileIsReady(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	var logins, asks atomic.Int32
	srv := rapidsServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/files/check-and-add" || body["file"] != link {
			t.Errorf("unexpected request: %s %v", r.URL.Path, body)
		}
		if asks.Add(1) < 3 {
			_, _ = io.WriteString(w, rapidsFile(2, 60, ""))
			return
		}
		_, _ = io.WriteString(w, rapidsFile(3, 100, "https://s2.rapids.pl/get/a.zip"))
	})
	r := rapidsAt(srv.URL)

	got, err := r.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://s2.rapids.pl/get/a.zip" || logins.Load() != 1 || asks.Load() != 3 {
		t.Errorf("Unlock = %+v after %d logins and %d asks", got, logins.Load(), asks.Load())
	}
	if r.HostLimit("rapidgator.net") != 1 {
		t.Error("Rapids files should open one connection")
	}
}

func TestRapidsGivesUpOnAFileStillOnItsWay(t *testing.T) {
	srv := rapidsServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, rapidsFile(1, 20, ""))
	})
	r := rapidsAt(srv.URL)
	r.pollFor = 0

	_, err := r.Unlock(context.Background(), "https://1fichier.com/?abc")
	if err == nil || !strings.Contains(err.Error(), "still on its way to Rapids' server (20%)") {
		t.Fatalf("Unlock = %v, want it to give up while the file is fetched", err)
	}
}

func TestRapidsLogsInAgainWhenTheTokenIsRefused(t *testing.T) {
	var logins atomic.Int32
	srv := rapidsServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"transfer":1024}`)
	})
	r := rapidsAt(srv.URL)
	r.token, r.since = "stale", time.Now()

	if _, err := r.Account(context.Background()); err != nil {
		t.Fatalf("Account: %v", err)
	}
	if n := logins.Load(); n != 1 {
		t.Errorf("logged in %d times, want once after the refused token", n)
	}
}

func TestRapidsRenewsAnOldToken(t *testing.T) {
	var logins atomic.Int32
	srv := rapidsServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"transfer":1024}`)
	})
	r := rapidsAt(srv.URL)
	r.token, r.since = rapidsTestToken, time.Now().Add(-time.Hour)

	if _, err := r.Account(context.Background()); err != nil {
		t.Fatalf("Account: %v", err)
	}
	if n := logins.Load(); n != 1 {
		t.Errorf("logged in %d times, want a fresh token", n)
	}
}

func TestRapidsUnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"failed fetch", 200, rapidsFile(4, 0, ""), "could not fetch the file from the hoster"},
		{"no file", 200, `{"data":[]}`, "answered without the file"},
		{"blocked", 403, `{"code":3,"message":"Konto zablokowane"}`, "account cannot be used right now (Konto zablokowane)"},
		{"captcha", 423, `{"code":5,"message":""}`, "log in once on rapids.pl"},
		{"other", 500, `<html>`, "refused with HTTP 500"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := rapidsServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			_, _ = io.WriteString(w, c.body)
		})
		_, err := rapidsAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.HasPrefix(msg, "rapids /files/check-and-add: ") || !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if strings.Contains(msg, rapidsTestToken) {
			t.Errorf("%s: the token leaked into %q", c.name, msg)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestRapidsHostsKeepsTheActiveServices(t *testing.T) {
	srv := rapidsServer(t, nil, nil)

	hosts, err := rapidsAt(srv.URL).Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 3 || !hosts["alfafile.net"] || !hosts["rg.to"] || hosts["chomikuj.pl"] {
		t.Errorf("Hosts = %v", hosts)
	}
}

func TestRapidsAccountReadsTheTransferLeft(t *testing.T) {
	cases := []struct {
		body string
		tier string
		left int64
	}{
		{`{"id":7,"username":"knight","transfer":"53687091200"}`, "premium", 53687091200},
		{`{"data":{"transfer":1024}}`, "premium", 1024},
		{`{"id":7,"transfer":null}`, "free", 0},
	}
	for _, c := range cases {
		srv := rapidsServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/users" {
				t.Errorf("unexpected request: %s", r.URL.Path)
			}
			_, _ = io.WriteString(w, c.body)
		})
		info, err := rapidsAt(srv.URL).Account(context.Background())
		if err != nil {
			t.Fatalf("Account: %v", err)
		}
		if info.Tier != c.tier || info.Traffic.LimitBytes != c.left {
			t.Errorf("Account from %s = %+v, want %s with %d left", c.body, info, c.tier, c.left)
		}
	}
}

func TestRapidsAuthenticateReportsARefusedLogin(t *testing.T) {
	srv := rapidsServer(t, nil, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("a call went out after a refused login: %s", r.URL.Path)
	})
	r := NewRapids(rapidsTestUser, "wrong-password")
	r.base = srv.URL

	err := r.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "rapids /auth/login: the username or password was refused (Invalid credentials)") {
		t.Fatalf("Authenticate = %v, want the refused login", err)
	}
	if strings.Contains(err.Error(), "wrong-password") {
		t.Error("the password leaked into the error")
	}
}
