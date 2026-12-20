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

// The bodies follow the fields JDownloader's BoxbitApp.java reads, and the
// refusals the live API sends: 401 with "Unauthenticated." and 422 with the
// keys per field.

const (
	boxbitTestUser  = "knight@example.com"
	boxbitTestPass  = "s3cret-pass"
	boxbitTestToken = "test-token"
	boxbitTestUUID  = "6f1c2d4e-0000-4000-8000-123456789abc"
)

func boxbitAt(base string) *Boxbit {
	b := NewBoxbit(boxbitTestUser, boxbitTestPass)
	b.base = base
	return b
}

const boxbitUserBody = `{"uuid":"` + boxbitTestUUID + `","email":"knight@example.com","subscription":{"current":{
	"is_active":true,"end_date":"2027-01-31T12:00:00.000Z","package_name":"Pro",
	"filehosts":[
		{"details":{"identifier":"rapidgator","status":"working"}},
		{"details":{"identifier":"1fichier","status":"working"}},
		{"details":{"identifier":"turbobit","status":"maintenance"}},
		{"details":{"identifier":"gone","status":"working"}}]}}}`

const boxbitDomainsBody = `{"rapidgator":["rapidgator.net","rg.to"],"1fichier":["1fichier.com","WWW.Pjointe.com"],
	"turbobit":["turbobit.net"],"mega":["mega.nz"]}`

// boxbitServer logs in with the test login and hands every other path to
// answer, after checking that the call carries the token.
func boxbitServer(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/auth/login" {
			if logins != nil {
				logins.Add(1)
			}
			var got map[string]string
			_ = json.NewDecoder(r.Body).Decode(&got)
			if got["email"] != boxbitTestUser || got["password"] != boxbitTestPass {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"message":"Unauthenticated."}`)
				return
			}
			_, _ = io.WriteString(w, `{"user":{"uuid":"`+boxbitTestUUID+`"},
				"auth":{"access_token":"`+boxbitTestToken+`","token_type":"bearer","expires_in":3600}}`)
			return
		}
		if r.URL.Path == "/filehosts/domains" {
			_, _ = io.WriteString(w, boxbitDomainsBody)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+boxbitTestToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"message":"Unauthenticated."}`)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/users/"+boxbitTestUUID+"/") {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBoxbitUnlockLogsInOnceAndReturnsTheLink(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	var logins atomic.Int32
	srv := boxbitServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/users/"+boxbitTestUUID+"/downloader/request-file" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var got map[string]string
		_ = json.NewDecoder(r.Body).Decode(&got)
		if got["link"] != link {
			t.Errorf("link = %q, want the hoster link", got["link"])
		}
		_, _ = io.WriteString(w, `{"link":"https://download.boxbit.app/0123456789abcdef0123456789abcdef/a.zip","max_chunks":4}`)
	})
	b := boxbitAt(srv.URL)

	for range 2 {
		got, err := b.Unlock(context.Background(), link)
		if err != nil {
			t.Fatalf("Unlock: %v", err)
		}
		if got.URL != "https://download.boxbit.app/0123456789abcdef0123456789abcdef/a.zip" {
			t.Errorf("Unlock = %+v, want the download link", got)
		}
	}
	if n := logins.Load(); n != 1 {
		t.Errorf("logged in %d times for two unlocks, want once", n)
	}
	if got := b.HostLimit("rapidgator.net"); got != 4 {
		t.Errorf("HostLimit after the unlock = %d, want its max_chunks", got)
	}
	if got := b.HostLimit("1fichier.com"); got != 1 {
		t.Errorf("HostLimit of a host not unlocked yet = %d, want one connection", got)
	}
}

func TestBoxbitLogsInAgainWhenTheTokenIsRefused(t *testing.T) {
	var logins, unlocks atomic.Int32
	srv := boxbitServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		if unlocks.Add(1) == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"message":"Unauthenticated."}`)
			return
		}
		_, _ = io.WriteString(w, `{"link":"https://download.boxbit.app/x","max_chunks":1}`)
	})

	got, err := boxbitAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc123")
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://download.boxbit.app/x" {
		t.Errorf("Unlock = %+v, want the link from the retry", got)
	}
	if logins.Load() != 2 || unlocks.Load() != 2 {
		t.Errorf("%d logins and %d unlocks, want one fresh login and one retry", logins.Load(), unlocks.Load())
	}
}

func TestBoxbitUnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"not in the plan", 422, `{"message":"Filehost missing","errors":["user_missing_filehost"]}`, "not part of the subscription"},
		{"unsupported", 422, `{"message":"Unsupported","errors":["unsupported_filehost"]}`, "does not support this hoster"},
		{"hoster down", 422, `{"message":"Unavailable","errors":["filehost_unavailable"]}`, "cannot reach this hoster right now"},
		{"quota", 422, `{"message":"Quota","errors":["filehost_traffic_quota_exceeded"]}`, "quota for this hoster is used up"},
		{"busy", 429, `{"message":"Busy","errors":["busy_worker"]}`, "Boxbit is busy"},
		{"password", 422, `{"message":"Password","errors":["wrong_password"]}`, "needs a password"},
		{"dead link", 422, `{"message":"Not found","errors":["file_not_found"]}`, "link is probably dead"},
		{"expired plan", 422, `{"message":"Inactive","errors":["subscription_not_active"]}`, "subscription is not active"},
		{"unknown key", 422, `{"message":"Something odd","errors":["odd_key"]}`, "Something odd"},
		{"no link", 200, `{"max_chunks":1}`, "no direct link returned"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := boxbitServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			_, _ = io.WriteString(w, c.body)
		})
		_, err := boxbitAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc123")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if strings.Contains(msg, boxbitTestPass) || strings.Contains(msg, boxbitTestToken) || strings.Contains(msg, boxbitTestUUID) {
			t.Errorf("%s: a secret leaked into %q", c.name, msg)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestBoxbitHostsAreTheWorkingHostersOfTheSubscription(t *testing.T) {
	srv := boxbitServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query()["with[]"]; len(got) == 0 {
			t.Errorf("the user details were read without the subscription: %s", r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, boxbitUserBody)
	})

	hosts, err := boxbitAt(srv.URL).Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	for _, want := range []string{"rapidgator.net", "rg.to", "1fichier.com", "pjointe.com"} {
		if !hosts[want] {
			t.Errorf("Hosts is missing %q: %v", want, hosts)
		}
	}
	for _, not := range []string{"turbobit.net", "mega.nz"} {
		if hosts[not] {
			t.Errorf("Hosts claimed %q", not)
		}
	}
}

func TestBoxbitWithoutAnActiveSubscriptionHasNoHostsAndReadsFree(t *testing.T) {
	for _, body := range []string{
		`{"uuid":"x","subscription":{"current":null}}`,
		`{"uuid":"x","subscription":{"current":{"is_active":false,"end_date":"2025-01-01T00:00:00.000Z","filehosts":[]}}}`,
	} {
		srv := boxbitServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, body)
		})
		b := boxbitAt(srv.URL)
		if _, err := b.Hosts(context.Background()); err == nil || !strings.Contains(err.Error(), "not active") {
			t.Errorf("Hosts from %s = %v, want the inactive subscription", body, err)
		}
		info, err := b.Account(context.Background())
		if err != nil {
			t.Fatalf("Account: %v", err)
		}
		if info.Tier != "free" || !info.ExpiresAt.IsZero() {
			t.Errorf("Account from %s = %+v, want free without expiry", body, info)
		}
	}
}

func TestBoxbitAccountReadsTheEndOfTheSubscription(t *testing.T) {
	srv := boxbitServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, boxbitUserBody)
	})

	info, err := boxbitAt(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if want := time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC); info.Tier != "premium" || !info.ExpiresAt.Equal(want) {
		t.Errorf("Account = %+v, want premium until %v", info, want)
	}
}

func TestBoxbitAuthenticateReportsARefusedLogin(t *testing.T) {
	srv := boxbitServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a call went out after a refused login: %s", r.URL.Path)
	})
	b := NewBoxbit(boxbitTestUser, "wrong-password")
	b.base = srv.URL

	err := b.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "email or password was refused") {
		t.Fatalf("Authenticate = %v, want the refused login", err)
	}
	if strings.Contains(err.Error(), "wrong-password") {
		t.Error("the password leaked into the error")
	}
}

func TestBoxbitAuthenticateWithoutALoginAsksForOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a request went out without a login: %s", r.URL.Path)
	}))
	defer srv.Close()
	b := NewBoxbit("", "")
	b.base = srv.URL

	if err := b.Authenticate(context.Background()); err == nil || !strings.Contains(err.Error(), "email and a password are required") {
		t.Fatalf("Authenticate = %v, want it to ask for both", err)
	}
}

func TestBoxbitRefusesAnAnswerThatIsNotJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "<html><title>502 Bad Gateway</title></html>")
	}))
	defer srv.Close()

	err := boxbitAt(srv.URL).Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unreadable answer (502 Bad Gateway)") {
		t.Fatalf("Authenticate = %v, want an unreadable answer", err)
	}
}
