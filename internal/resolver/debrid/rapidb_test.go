package debrid

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The refusals and the shape of /system/config are what the live API sends;
// the other bodies carry the fields JDownloader's RapidbIt.java reads.

const (
	rapidbTestEmail = "knight@example.com"
	rapidbTestPass  = "s3cret-pass"
	rapidbTestToken = "tok-5e6f7a"
)

const rapidbConfigBody = `{"config_timestamp":1735698908,"login_on":true,
	"levels":[{"id":1,"name":"Basic","points_free_mb":0},{"id":2,"name":"Pro","points_free_mb":500}],
	"filehostings":[
		{"id":1,"name":"1fichier","status":1,"status_reason":null,"domains":["1fichier.com"]},
		{"id":2,"name":"4shared","status":-1,"status_reason":null,"domains":["www.4shared.com"]},
		{"id":3,"name":"rapidgator","status":1,"status_reason":null,"domains":["rapidgator.net","rg.to"]}]}`

func rapidbAt(base string) *Rapidb {
	r := NewRapidb(rapidbTestEmail, rapidbTestPass)
	r.base = base
	r.pollEvery = time.Millisecond
	return r
}

// rapidbServer serves /users/login for the test login and /system/config to
// anyone, and hands every call with the test token to answer.
func rapidbServer(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/users/login":
			if logins != nil {
				logins.Add(1)
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["email"] != rapidbTestEmail || body["password"] != rapidbTestPass || body["never_expires"] != true {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":101001,"data":[]}`)
				return
			}
			_, _ = io.WriteString(w, `{"access_token":"`+rapidbTestToken+`","level_id":2}`)
			return
		case "/system/config":
			_, _ = io.WriteString(w, rapidbConfigBody)
			return
		}
		if r.Header.Get("Auth") != rapidbTestToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":106,"data":[]}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRapidbUnlockWaitsUntilTheFileHasItsLink(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	var logins, polls atomic.Int32
	srv := rapidbServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/services/downloadfile":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["url"] != link {
				t.Errorf("url = %v, want the hoster link", body["url"])
			}
			_, _ = io.WriteString(w, `{"error":0,"file_id":4711}`)
		case "/files":
			if r.URL.Query().Get("id") != "4711" || r.URL.Query().Get("limit") != "1" {
				t.Errorf("files query = %s", r.URL.RawQuery)
			}
			if polls.Add(1) < 3 {
				_, _ = io.WriteString(w, `{"result":[{"id":4711,"download_url":null,"download_percent":35}]}`)
				return
			}
			_, _ = io.WriteString(w, `{"result":[{"id":4711,"download_url":"https://dl1.rapidb.it/f/4711/a.zip","download_percent":100}]}`)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	})
	r := rapidbAt(srv.URL)

	got, err := r.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://dl1.rapidb.it/f/4711/a.zip" {
		t.Errorf("Unlock = %+v", got)
	}
	if logins.Load() != 1 || polls.Load() != 3 || len(r.files) != 0 {
		t.Errorf("%d logins, %d polls and %v kept, want one login, three polls and nothing kept", logins.Load(), polls.Load(), r.files)
	}
}

func TestRapidbPicksUpTheFileOfAnEarlierTry(t *testing.T) {
	const link = "https://1fichier.com/?abc"
	var adds, polls atomic.Int32
	srv := rapidbServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/services/downloadfile" {
			adds.Add(1)
			_, _ = io.WriteString(w, `{"file_id":"88"}`)
			return
		}
		if polls.Add(1) == 1 {
			_, _ = io.WriteString(w, `{"result":[]}`)
			return
		}
		_, _ = io.WriteString(w, `{"result":[{"download_url":"https://dl1.rapidb.it/f/88"}]}`)
	})
	r := rapidbAt(srv.URL)
	r.pollFor = 0

	_, err := r.Unlock(context.Background(), link)
	if err == nil || !strings.Contains(err.Error(), "still on its way to Rapidb's server (0%)") {
		t.Fatalf("first Unlock = %v, want it to give up while the file is fetched", err)
	}
	r.pollFor = time.Minute
	got, err := r.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("second Unlock: %v", err)
	}
	if got.URL != "https://dl1.rapidb.it/f/88" || adds.Load() != 1 {
		t.Errorf("Unlock = %+v after %d adds, want the first file's link", got, adds.Load())
	}
}

func TestRapidbLogsInAgainWhenTheTokenIsRefused(t *testing.T) {
	var logins atomic.Int32
	srv := rapidbServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"level_id":0,"points":0}`)
	})
	r := rapidbAt(srv.URL)
	r.token = "stale"

	if _, err := r.Account(context.Background()); err != nil {
		t.Fatalf("Account: %v", err)
	}
	if n := logins.Load(); n != 1 {
		t.Errorf("logged in %d times, want once after the refused token", n)
	}
}

func TestRapidbUnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"banned", `{"error":105,"data":[]}`, "banned after too many failed logins"},
		{"scope", `{"error":107,"data":[]}`, "may not use this call"},
		{"unknown", `{"error":2001,"data":[]}`, "refused with error 2001"},
		{"no id", `{"error":0}`, "answered without a file id"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := rapidbServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, c.body)
		})
		_, err := rapidbAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.HasPrefix(msg, "rapidb /services/downloadfile: ") || !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestRapidbHostsKeepsTheWorkingHosters(t *testing.T) {
	srv := rapidbServer(t, nil, nil)

	hosts, err := rapidbAt(srv.URL).Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 3 || !hosts["1fichier.com"] || !hosts["rg.to"] || hosts["4shared.com"] {
		t.Errorf("Hosts = %v", hosts)
	}
}

func TestRapidbAccountCountsPointsAndThePlansFreeAllowance(t *testing.T) {
	cases := []struct {
		body string
		tier string
		left int64
	}{
		{`{"level_id":2,"points":2000000000,"points_free_used":100000000}`, "premium", 2400000000},
		{`{"level_id":1,"points":"5000"}`, "premium", 5000},
		{`{"level_id":0,"points":0}`, "free", 0},
	}
	for _, c := range cases {
		srv := rapidbServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/users/me" {
				t.Errorf("unexpected request: %s", r.URL.Path)
			}
			_, _ = io.WriteString(w, c.body)
		})
		info, err := rapidbAt(srv.URL).Account(context.Background())
		if err != nil {
			t.Fatalf("Account: %v", err)
		}
		if info.Tier != c.tier || info.Traffic.LimitBytes != c.left {
			t.Errorf("Account from %s = %+v, want %s with %d left", c.body, info, c.tier, c.left)
		}
	}
}

func TestRapidbAuthenticateReportsARefusedLogin(t *testing.T) {
	srv := rapidbServer(t, nil, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("a call went out after a refused login: %s", r.URL.Path)
	})
	r := NewRapidb(rapidbTestEmail, "wrong-password")
	r.base = srv.URL

	err := r.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "email address or password was refused (error 101001)") {
		t.Fatalf("Authenticate = %v, want the refused login", err)
	}
	if strings.Contains(err.Error(), "wrong-password") {
		t.Error("the password leaked into the error")
	}
}
