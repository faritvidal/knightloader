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
)

// The refusals are the ones the live API sends for a wrong login and a dead
// token; the other bodies are shaped after what JDownloader's RapideoCore.java
// reads from them.

const (
	rapideoTestUser  = "knight"
	rapideoTestPass  = "s3cret-pass"
	rapideoTestToken = "4f1c9b7e2d"
)

func rapideoAt(base string) *Rapideo {
	r := NewNoPremium(rapideoTestUser, rapideoTestPass)
	r.base = base
	return r
}

// rapideoServer answers /api/rest/login for the test login and hands every
// other API call to answer, after checking that it is a JSON POST with the
// token and the device fields.
func rapideoServer(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, path string, body map[string]any)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/clipboard.php" {
			answer(w, r.URL.Path, nil)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("%s %s with %q, want a JSON POST", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("%s: body is not JSON: %v", r.URL.Path, err)
		}
		if body["device"] != "KnightLoader" {
			t.Errorf("%s: device = %v", r.URL.Path, body["device"])
		}
		path := strings.TrimPrefix(r.URL.Path, "/api/rest")
		if path == "/login" {
			if logins != nil {
				logins.Add(1)
			}
			if body["login"] != rapideoTestUser || body["password"] != rapideoTestPass {
				_, _ = io.WriteString(w, `{"error":3,"message":"Invalid username or password"}`)
				return
			}
			_, _ = io.WriteString(w, `{"logged":true,"authtoken":"`+rapideoTestToken+`"}`)
			return
		}
		if body["authtoken"] != rapideoTestToken {
			_, _ = io.WriteString(w, `{"error":1,"message":"Authtoken invalid"}`)
			return
		}
		answer(w, path, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRapideoSitesShareOneClient(t *testing.T) {
	for _, c := range []struct {
		svc       *Rapideo
		id, label string
		base      string
	}{
		{NewRapideo("u", "p"), "rapideo", "Rapideo", "https://www.rapideo.net"},
		{NewNoPremium("u", "p"), "nopremium", "NoPremium", "https://www.nopremium.pl"},
		{NewTwojLimit("u", "p"), "twojlimit", "TwojLimit", "https://www.twojlimit.pl"},
	} {
		if c.svc.ID() != c.id || c.svc.Label() != c.label || c.svc.base != c.base {
			t.Errorf("%s = %s, %s at %s", c.id, c.svc.ID(), c.svc.Label(), c.svc.base)
		}
	}
}

func TestRapideoUnlockTradesTheHashForTheDirectLink(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	var logins atomic.Int32
	srv := rapideoServer(t, &logins, func(w http.ResponseWriter, path string, body map[string]any) {
		switch path {
		case "/files/check":
			if body["url"] != link {
				t.Errorf("url = %v, want the hoster link", body["url"])
			}
			_, _ = io.WriteString(w, `{"file":{"hash":"9a8b7c","url":"`+link+`"}}`)
		case "/files/download":
			if body["hash"] != "9a8b7c" || body["mode"] != "qnap" {
				t.Errorf("download body = %v", body)
			}
			_, _ = io.WriteString(w, `{"file":{"url":"https://s12.nopremium.pl/dl/9a8b7c/a.zip"}}`)
		default:
			t.Errorf("unexpected request: %s", path)
		}
	})
	r := rapideoAt(srv.URL)

	for range 2 {
		got, err := r.Unlock(context.Background(), link)
		if err != nil {
			t.Fatalf("Unlock: %v", err)
		}
		if got.URL != "https://s12.nopremium.pl/dl/9a8b7c/a.zip" {
			t.Errorf("Unlock = %+v", got)
		}
	}
	if n := logins.Load(); n != 1 {
		t.Errorf("logged in %d times for two unlocks, want once", n)
	}
}

func TestRapideoLogsInAgainWhenTheTokenIsRefused(t *testing.T) {
	var logins, checks atomic.Int32
	srv := rapideoServer(t, &logins, func(w http.ResponseWriter, path string, _ map[string]any) {
		if path == "/files/check" && checks.Add(1) == 1 {
			_, _ = io.WriteString(w, `{"error":1,"message":"Authtoken invalid"}`)
			return
		}
		if path == "/files/check" {
			_, _ = io.WriteString(w, `{"file":{"hash":"h"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"file":{"url":"https://s1.nopremium.pl/dl/h"}}`)
	})

	if _, err := rapideoAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if logins.Load() != 2 || checks.Load() != 2 {
		t.Errorf("%d logins and %d checks, want one fresh login and one retry", logins.Load(), checks.Load())
	}
}

func TestRapideoUnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"hoster off", `{"file":{"error":15,"message":"Hosting nie obslugiwany"}}`, "hoster is not supported right now (Hosting nie obslugiwany)"},
		{"dead link", `{"file":{"error":2,"message":"File not found"}}`, "the link was refused (File not found)"},
		{"account", `{"error":4,"message":"Account blocked"}`, "account cannot be used right now (Account blocked)"},
		{"no hash", `{"file":{}}`, "answered without a file hash"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := rapideoServer(t, nil, func(w http.ResponseWriter, _ string, _ map[string]any) {
			_, _ = io.WriteString(w, c.body)
		})
		_, err := rapideoAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.HasPrefix(msg, "nopremium ") || !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if strings.Contains(msg, rapideoTestPass) || strings.Contains(msg, rapideoTestToken) {
			t.Errorf("%s: a secret leaked into %q", c.name, msg)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestRapideoHostsReadsEveryDomainOfTheList(t *testing.T) {
	srv := rapideoServer(t, nil, func(w http.ResponseWriter, path string, _ map[string]any) {
		if path != "/clipboard.php" {
			t.Errorf("unexpected request: %s", path)
		}
		_, _ = io.WriteString(w, `[
			{"name":"turbobit","name_simple":"turbobit","domains":["turbobit.net","turb.to"],"sdownload":"0"},
			{"name":"4shared","name_simple":"4shared","domains":["WWW.4shared.com"],"sdownload":"1"},
			{"name":"broken","domains":["nodot"]}]`)
	})

	hosts, err := rapideoAt(srv.URL).Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 3 || !hosts["turbobit.net"] || !hosts["turb.to"] || !hosts["4shared.com"] {
		t.Errorf("Hosts = %v", hosts)
	}
}

func TestRapideoAccountReportsTheTransferLeft(t *testing.T) {
	cases := []struct {
		body     string
		tier     string
		limitGiB float64
	}{
		{`{"account":{"premium_active":false,"transfer_left_gb":"12.5","bonus_left_gb":0.5}}`, "premium", 13},
		{`{"account":{"premium_active":true,"transfer_left_gb":0}}`, "premium", 0},
		{`{"account":{"premium_active":false,"transfer_left_gb":0,"bonus_left_gb":"0"}}`, "free", 0},
	}
	for _, c := range cases {
		srv := rapideoServer(t, nil, func(w http.ResponseWriter, path string, _ map[string]any) {
			if path != "/account" {
				t.Errorf("unexpected request: %s", path)
			}
			_, _ = io.WriteString(w, c.body)
		})
		info, err := rapideoAt(srv.URL).Account(context.Background())
		if err != nil {
			t.Fatalf("Account: %v", err)
		}
		if info.Tier != c.tier || info.Traffic.LimitBytes != int64(c.limitGiB*(1<<30)) || info.Traffic.UsedBytes != 0 {
			t.Errorf("Account from %s = %+v", c.body, info)
		}
	}
}

func TestRapideoAuthenticateReportsARefusedLogin(t *testing.T) {
	srv := rapideoServer(t, nil, func(_ http.ResponseWriter, path string, _ map[string]any) {
		t.Errorf("a call went out after a refused login: %s", path)
	})
	r := NewRapideo(rapideoTestUser, "wrong-password")
	r.base = srv.URL

	err := r.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "username or password was refused (Invalid username or password)") {
		t.Fatalf("Authenticate = %v, want the refused login", err)
	}
	if strings.Contains(err.Error(), "wrong-password") {
		t.Error("the password leaked into the error")
	}
}

func TestRapideoRefusesAnAnswerThatIsNotJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "<html><title>Dostęp zabroniony</title></html>")
	}))
	defer srv.Close()

	err := rapideoAt(srv.URL).Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unreadable answer (403 Forbidden)") {
		t.Fatalf("Authenticate = %v, want an unreadable answer", err)
	}
}
