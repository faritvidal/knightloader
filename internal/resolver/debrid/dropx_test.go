package debrid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The bodies follow JDownloader's DropxTo.java, and the refusal of a wrong
// key is the one the live API sends.

const dropxTestKey = "dxp_0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func dropxAt(base string) *DropX {
	x := NewDropX(dropxTestKey)
	x.base = base
	return x
}

// dropxServer checks that every call is a form POST with the key as a bearer
// token and hands it to answer.
func dropxServer(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.RawQuery != "" {
			t.Errorf("%s %s?%s, want a POST without a query", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer "+dropxTestKey {
			_, _ = io.WriteString(w, `{"success":false,"status":1,"msg":"Nieprawidłowy klucz API. Wygeneruj nowy na dropx.to\/panel\/security."}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDropXUnlockPostsTheLinkAndReturnsTheDownload(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	srv := dropxServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/download" || r.PostFormValue("url") != link {
			t.Errorf("unexpected request: %s url=%q", r.URL.Path, r.PostFormValue("url"))
		}
		_, _ = io.WriteString(w, `{"success":true,"data":{"link":"https://s4.dropx.to/dl/9f8e7d/a.zip","maxchunks":4,"resumable":true}}`)
	})

	got, err := dropxAt(srv.URL).Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://s4.dropx.to/dl/9f8e7d/a.zip" {
		t.Errorf("Unlock = %+v, want the download link", got)
	}
}

func TestDropXUnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"account", `{"success":false,"status":60,"msg":"Limit dzienny","retry_in_seconds":600}`, "account cannot download right now (Limit dzienny)"},
		{"dead link", `{"success":false,"status":101,"msg":"Plik nie istnieje"}`, "link is probably dead"},
		{"password", `{"success":false,"status":110,"msg":"Haslo"}`, "needs a password"},
		{"hoster down", `{"success":false,"status":103,"msg":"Hosting niedostepny"}`, "cannot use this hoster right now"},
		{"other link status", `{"success":false,"status":104,"msg":"Plik za duzy"}`, "refused with status 104 (Plik za duzy)"},
		{"no reason", `{"success":false}`, "refused without a reason"},
		{"no link", `{"success":true,"data":{"maxchunks":1}}`, "no direct link returned"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := dropxServer(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, c.body)
		})
		_, err := dropxAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc123")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if strings.Contains(msg, dropxTestKey) {
			t.Errorf("%s: the key leaked into %q", c.name, msg)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestDropXHostsSkipsHostsThatAreDownAndKeepsTheirChunkCaps(t *testing.T) {
	srv := dropxServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hosts" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"success":true,"supportedhosts":[
			{"host":"rapidgator.net","maxChunks":4,"maxDownloads":5,"resumable":true,"currently_working":true},
			{"host":"WWW.Nitroflare.com","maxChunks":8,"maxDownloads":5,"resumable":false,"currently_working":true},
			{"host":"katfile.com","maxChunks":2,"maxDownloads":5,"resumable":true,"currently_working":false},
			{"host":"broken","currently_working":true},
			"not an object"]}`)
	})
	x := dropxAt(srv.URL)

	hosts, err := x.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if !hosts["rapidgator.net"] || !hosts["nitroflare.com"] || len(hosts) != 2 {
		t.Errorf("Hosts = %v, want the two working hosters", hosts)
	}
	for host, want := range map[string]int{"rapidgator.net": 4, "nitroflare.com": 1, "1fichier.com": 1} {
		if got := x.HostLimit(host); got != want {
			t.Errorf("HostLimit(%s) = %d, want %d", host, got, want)
		}
	}
}

func TestDropXAccountReadsTheDaysTrafficAndThePremiumLeft(t *testing.T) {
	srv := dropxServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/account" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"success":true,"account":{"type":"premium","type_label":"Premium (30 dni)",
			"trafficmax_daily":107374182400,"trafficleft":96636764160,"timeleft":864000000}}`)
	})

	before := time.Now()
	info, err := dropxAt(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "premium" || info.Traffic.LimitBytes != 107374182400 || info.Traffic.UsedBytes != 10737418240 {
		t.Errorf("Account = %+v, want premium with 10 of 100 GiB used", info)
	}
	if left := info.ExpiresAt.Sub(before); left < 10*24*time.Hour || left > 10*24*time.Hour+time.Minute {
		t.Errorf("ExpiresAt is %v away, want ten days", left)
	}
}

func TestDropXAccountWithoutPremiumReadsFree(t *testing.T) {
	srv := dropxServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"success":true,"account":{"type":"free","type_label":"Darmowe","trafficmax_daily":0,"trafficleft":0}}`)
	})

	info, err := dropxAt(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "free" || !info.ExpiresAt.IsZero() || info.Traffic.LimitBytes != 0 {
		t.Errorf("Account = %+v, want free", info)
	}
}

func TestDropXReportsARefusedKey(t *testing.T) {
	srv := dropxServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a call got through with a wrong key: %s", r.URL.Path)
	})
	x := NewDropX("dxp_wrong")
	x.base = srv.URL

	_, err := x.Account(context.Background())
	if err == nil || !strings.Contains(err.Error(), "API key was refused") {
		t.Fatalf("Account = %v, want the refused key", err)
	}
	if strings.Contains(err.Error(), "dxp_wrong") {
		t.Error("the key leaked into the error")
	}
}

func TestDropXWithoutAKeyAsksForOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a request went out without a key: %s", r.URL.Path)
	}))
	defer srv.Close()
	x := NewDropX(" ")
	x.base = srv.URL

	if _, err := x.Account(context.Background()); err == nil || !strings.Contains(err.Error(), "API key is required") {
		t.Fatalf("Account = %v, want it to ask for a key", err)
	}
}
