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

// The refusal for a bad key is what the live API sends; the other bodies
// carry the fields JDownloader's ZapiszSe.java reads.

const zapiszTestKey = "za_0000000000000000000000000000000000000000000000000000000000000000"

func zapiszAt(base string) *Zapisz {
	z := NewZapisz(zapiszTestKey)
	z.base = base
	z.pollEvery = time.Millisecond
	return z
}

// zapiszServer refuses a call without the test key the way the live API does
// and hands the others to answer.
func zapiszServer(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer "+zapiszTestKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"code":"INVALID_API_KEY"}}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestZapiszUnlockAddsTheLinkAndWaitsForTheFile(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	var adds, asks atomic.Int32
	srv := zapiszServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			adds.Add(1)
			var body map[string][]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(body["links"]) != 1 || body["links"][0] != link || r.Header.Get("Idempotency-Key") == "" {
				t.Errorf("add = %v with key %q", body, r.Header.Get("Idempotency-Key"))
			}
			_, _ = io.WriteString(w, `{"results":[{"link":"`+link+`","status":"added","file_id":31337}]}`)
		case "/files/31337/download":
			if asks.Add(1) < 3 {
				w.WriteHeader(http.StatusConflict)
				_, _ = io.WriteString(w, `{"error":{"code":"FILE-NOT-READY"}}`)
				return
			}
			_, _ = io.WriteString(w, `{"download":{"url":"https://dl.zapisz.se/d/31337/a.zip","chunks":4,"resume":true}}`)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	})
	z := zapiszAt(srv.URL)

	got, err := z.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://dl.zapisz.se/d/31337/a.zip" || adds.Load() != 1 || asks.Load() != 3 {
		t.Errorf("Unlock = %+v after %d adds and %d asks", got, adds.Load(), asks.Load())
	}
	if z.HostLimit("rapidgator.net") != 4 || z.HostLimit("1fichier.com") != 1 {
		t.Errorf("HostLimit = %d and %d, want the unlock's 4 and the default 1", z.HostLimit("rapidgator.net"), z.HostLimit("1fichier.com"))
	}
}

func TestZapiszPicksUpTheFileOfAnEarlierTry(t *testing.T) {
	const link = "https://1fichier.com/?abc"
	var adds, asks atomic.Int32
	srv := zapiszServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/files" {
			adds.Add(1)
			_, _ = io.WriteString(w, `{"results":[{"status":"added","file_id":5}]}`)
			return
		}
		if asks.Add(1) == 1 {
			w.WriteHeader(http.StatusConflict)
			return
		}
		_, _ = io.WriteString(w, `{"download":{"url":"https://dl.zapisz.se/d/5","chunks":2,"resume":false}}`)
	})
	z := zapiszAt(srv.URL)
	z.pollFor = 0

	_, err := z.Unlock(context.Background(), link)
	if err == nil || !strings.Contains(err.Error(), "still being prepared") {
		t.Fatalf("first Unlock = %v, want it to give up while the file is prepared", err)
	}
	z.pollFor = time.Minute
	got, err := z.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("second Unlock: %v", err)
	}
	if got.URL != "https://dl.zapisz.se/d/5" || adds.Load() != 1 {
		t.Errorf("Unlock = %+v after %d adds, want the first file's link", got, adds.Load())
	}
	if z.HostLimit("1fichier.com") != 1 {
		t.Error("a download that cannot resume should open one connection")
	}
}

func TestZapiszUnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"hoster", 200, `{"results":[{"status":"rejected","error_code":"HOSTING-NOT-SUPPORTED"}]}`, "hoster is not supported"},
		{"balance", 200, `{"results":[{"status":"rejected","error_code":"INSUFFICIENT-TRANSFER"}]}`, "not enough transfer left (INSUFFICIENT-TRANSFER)"},
		{"other", 200, `{"results":[{"status":"rejected","error_code":"LINK-INVALID"}]}`, "not added (LINK-INVALID)"},
		{"empty", 200, `{"results":[]}`, "answered without a result"},
		{"rate", 429, `{"error":{"code":"RATE-LIMIT"}}`, "too many requests"},
		{"off", 503, `{"error":{"code":"API-DISABLED"}}`, "switched off for now (API-DISABLED)"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := zapiszServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			_, _ = io.WriteString(w, c.body)
		})
		_, err := zapiszAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.HasPrefix(msg, "zapisz /files: ") || !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestZapiszDropsAFileThatIsGone(t *testing.T) {
	srv := zapiszServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/files" {
			_, _ = io.WriteString(w, `{"results":[{"status":"added","file_id":9}]}`)
			return
		}
		w.WriteHeader(http.StatusGone)
		_, _ = io.WriteString(w, `{"error":{"code":"FILE-EXPIRED"}}`)
	})
	z := zapiszAt(srv.URL)

	_, err := z.Unlock(context.Background(), "https://1fichier.com/?abc")
	if err == nil || !strings.Contains(err.Error(), "file is gone from Zapisz.se (FILE-EXPIRED)") {
		t.Fatalf("Unlock = %v, want the gone file", err)
	}
	if len(z.files) != 0 {
		t.Errorf("a gone file is kept: %v", z.files)
	}
}

func TestZapiszHostsKeepsEnabledActiveHosters(t *testing.T) {
	srv := zapiszServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hosts" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"hosts":[
			{"key":"rapidgator","label":"Rapidgator","domains":["rapidgator.net","rg.to"],"transfer_percent":100,"enabled":true,"active":true},
			{"key":"katfile","label":"Katfile","domains":["katfile.com"],"transfer_percent":100,"enabled":true,"active":false},
			{"key":"nitro","label":"Nitroflare","domains":["nitroflare.com"],"transfer_percent":150,"enabled":false,"active":true}],
			"happy_hours":{"start_time":"00:00","end_time":"06:00","timezone":"Europe/Warsaw","excluded":["nitro"]}}`)
	})

	hosts, err := zapiszAt(srv.URL).Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 2 || !hosts["rapidgator.net"] || !hosts["rg.to"] {
		t.Errorf("Hosts = %v", hosts)
	}
}

func TestZapiszAccountReadsTheBalanceAndTheConnections(t *testing.T) {
	srv := zapiszServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"account":{"username":"knight","transfer_balance_bytes":21474836480},
			"limits":{"parallel_downloads":5},"download":{"chunks":3,"resume":true}}`)
	})
	z := zapiszAt(srv.URL)

	info, err := z.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "premium" || info.Traffic.LimitBytes != 20<<30 {
		t.Errorf("Account = %+v, want premium with 20 GiB left", info)
	}
	if z.HostLimit("rapidgator.net") != 3 {
		t.Errorf("HostLimit = %d, want the account's 3", z.HostLimit("rapidgator.net"))
	}
}

func TestZapiszAccountReportsARefusedKey(t *testing.T) {
	srv := zapiszServer(t, nil)
	z := NewZapisz("za_wrong")
	z.base = srv.URL

	_, err := z.Account(context.Background())
	if err == nil || !strings.Contains(err.Error(), "zapisz /account: the API key is invalid or revoked") {
		t.Fatalf("Account = %v, want the refused key", err)
	}
	if strings.Contains(err.Error(), "za_wrong") {
		t.Error("the key leaked into the error")
	}
}
