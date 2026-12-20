package debrid

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The bodies follow JDownloader's GeT24Org.java and the live API: the
// refusal of a wrong login comes with HTTP 403, and the host list is a plain
// array.

const (
	get24TestUser = "knight@example.com"
	get24TestPass = "s3cret-pass"
)

func get24At(base string) *GeT24 {
	g := NewGeT24(get24TestUser, get24TestPass)
	g.base = base
	return g
}

// get24Server checks the login on every POST and hands it to answer. The
// password itself must never arrive, only its SHA-256.
func get24Server(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	sum := sha256.Sum256([]byte(get24TestPass))
	hash := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/hosts/enabled" {
			_, _ = io.WriteString(w, `["mediafire.com","Rapidgator.net","www.turbobit.net","bare"]`)
			return
		}
		if r.Method != http.MethodPost || r.URL.RawQuery != "" {
			t.Errorf("%s %s?%s, want a POST without a query", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		_ = r.ParseForm()
		if strings.Contains(r.PostForm.Encode(), "s3cret") {
			t.Errorf("%s carried the password itself", r.URL.Path)
		}
		if r.PostFormValue("email") != get24TestUser || r.PostFormValue("passwd_sha256") != hash {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"ok":false,"reason":"invalid credentials"}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestGeT24UnlockPostsTheLinkAndKeepsItsChunkCap(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	srv := get24Server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/debrid/geturl" || r.PostFormValue("link") != link {
			t.Errorf("unexpected request: %s link=%q", r.URL.Path, r.PostFormValue("link"))
		}
		_, _ = io.WriteString(w, `{"ok":true,"url":"https://dl1.get24.org/f/abc/a.zip","max_chunks":2}`)
	})
	g := get24At(srv.URL)

	got, err := g.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://dl1.get24.org/f/abc/a.zip" {
		t.Errorf("Unlock = %+v, want the download link", got)
	}
	if g.HostLimit("rapidgator.net") != 2 || g.HostLimit("mediafire.com") != 1 {
		t.Errorf("HostLimit = %d and %d, want the unlock's cap and one connection", g.HostLimit("rapidgator.net"), g.HostLimit("mediafire.com"))
	}
}

func TestGeT24UnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"traffic", `{"ok":false,"reason":"no transfer"}`, "day's traffic is used up"},
		{"requests", `{"ok":false,"reason":"daily request limit exceeded"}`, "day's requests are used up"},
		{"host limit", `{"ok":false,"reason":"host daily limit exceeded"}`, "daily limit for this hoster"},
		{"host off", `{"ok":false,"reason":"host disabled"}`, "cannot use this hoster right now"},
		{"plan", `{"ok":false,"reason":"premiumX required"}`, "needs a higher plan"},
		{"dead link", `{"ok":false,"reason":"file removed"}`, "link is probably dead"},
		{"bad link", `{"ok":false,"reason":"wrong url"}`, "does not take this as a valid link"},
		{"unknown", `{"ok":false,"reason":"maintenance"}`, "maintenance"},
		{"no reason", `{"ok":false}`, "refused without a reason"},
		{"no link", `{"ok":true,"max_chunks":1}`, "no direct link returned"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := get24Server(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, c.body)
		})
		_, err := get24At(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc123")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestGeT24HostsReadsThePlainList(t *testing.T) {
	srv := get24Server(t, nil)

	hosts, err := get24At(srv.URL).Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if !hosts["mediafire.com"] || !hosts["rapidgator.net"] || !hosts["turbobit.net"] || len(hosts) != 3 {
		t.Errorf("Hosts = %v, want the three domains", hosts)
	}
}

func TestGeT24AccountReadsThePlanAndTheTrafficInGiB(t *testing.T) {
	srv := get24Server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/login" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"ok":true,"plan":"PremiumX","date_expire":"2027-03-01 18:30:00",
			"transfer_left_gib":15.5,"transfer_max_gib":20}`)
	})

	info, err := get24At(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if want := time.Date(2027, 3, 1, 18, 30, 0, 0, time.UTC); info.Tier != "premiumx" || !info.ExpiresAt.Equal(want) {
		t.Errorf("Account = %+v, want premiumx until %v", info, want)
	}
	if info.Traffic.LimitBytes != 20<<30 || info.Traffic.UsedBytes != 9<<29 {
		t.Errorf("Traffic = %+v, want 4.5 of 20 GiB used", info.Traffic)
	}
}

func TestGeT24AccountReadsTheOlderTrafficFieldsAndAFreePlan(t *testing.T) {
	srv := get24Server(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"plan":"free","date_expire":"2020-01-01","transfer_left":1,"transfer_max":2}`)
	})

	info, err := get24At(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "free" || !info.ExpiresAt.IsZero() || info.Traffic.LimitBytes != 2<<30 || info.Traffic.UsedBytes != 1<<30 {
		t.Errorf("Account = %+v, want free with 1 of 2 GiB used", info)
	}
}

func TestGeT24AuthenticateReportsARefusedLogin(t *testing.T) {
	srv := get24Server(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a call got through with a wrong login: %s", r.URL.Path)
	})
	g := NewGeT24(get24TestUser, "wrong-password")
	g.base = srv.URL

	err := g.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "email or password was refused") {
		t.Fatalf("Authenticate = %v, want the refused login", err)
	}
}

func TestGeT24WithoutALoginAsksForOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a request went out without a login: %s", r.URL.Path)
	}))
	defer srv.Close()
	g := NewGeT24(get24TestUser, "")
	g.base = srv.URL

	if err := g.Authenticate(context.Background()); err == nil || !strings.Contains(err.Error(), "email and a password are required") {
		t.Fatalf("Authenticate = %v, want it to ask for both", err)
	}
}
