package debrid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The refusals are the ones the live API sends for a missing login and a bad
// key; the other bodies carry the fields JDownloader's PlikoPl.java reads.

const (
	plikoTestUser = "knight"
	plikoTestPass = "s3cret-pass"
	plikoTestKey  = "issued-key"
)

const plikoAccountData = `{"apikey":"` + plikoTestKey + `","apikey_expires_in_seconds":86400,
	"premium":true,"trafficleft":3221225472,"trafficmax":10737418240,"timeleft":172800000,
	"supportedhosts":[
		{"host":"rapidgator.net","domains":["rapidgator.net","rg.to"],"maxChunks":4,"maxDownloads":5,"resumable":true,"trafficleft":0,"currently_working":true},
		{"host":"ddownload.com","domains":["ddownload.com","ddl.to"],"maxChunks":8,"maxDownloads":5,"resumable":false,"trafficleft":0,"currently_working":true},
		{"host":"katfile.com","domains":["katfile.com"],"maxChunks":2,"maxDownloads":5,"resumable":true,"trafficleft":0,"currently_working":false}]}`

func plikoAt(base string) *Pliko {
	p := NewPliko(plikoTestUser, plikoTestPass)
	p.base = base
	p.pollEvery = time.Millisecond
	return p
}

// plikoServer answers /account.php for the test login and hands every call
// with the test key to answer, after checking that secrets stay out of the
// query.
func plikoServer(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.RawQuery != "" {
			t.Errorf("%s %s?%s, want a POST without a query", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.PostFormValue("login") != "" {
			if logins != nil {
				logins.Add(1)
			}
			if r.PostFormValue("login") != plikoTestUser || r.PostFormValue("password") != plikoTestPass {
				_, _ = io.WriteString(w, `{"success":false,"status":2,"msg":"Invalid login or password"}`)
				return
			}
			_, _ = io.WriteString(w, `{"success":true,"status":0,"data":`+plikoAccountData+`}`)
			return
		}
		if r.PostFormValue("apikey") != plikoTestKey {
			_, _ = io.WriteString(w, `{"success":false,"status":4,"msg":"API token invalid or expired"}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPlikoUnlockWaitsForTheServerJob(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	var logins, polls atomic.Int32
	srv := plikoServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/download.php":
			if r.PostFormValue("link") != link {
				t.Errorf("link = %q", r.PostFormValue("link"))
			}
			_, _ = io.WriteString(w, `{"success":false,"status":120,"msg":"Queued","job_id":"j77","retry_in_seconds":0,"progress_percent":0}`)
		case "/status.php":
			if r.PostFormValue("job_id") != "j77" {
				t.Errorf("job_id = %q", r.PostFormValue("job_id"))
			}
			if polls.Add(1) < 3 {
				_, _ = io.WriteString(w, `{"success":false,"status":121,"msg":"Downloading","job_id":"j77","retry_in_seconds":0,"progress_percent":40}`)
				return
			}
			_, _ = io.WriteString(w, `{"success":true,"status":0,"data":{"ready":true,"direct_url":"https://s3.pliko.pl/get/j77/a.zip","resumable":true,"maxchunks":4}}`)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	})
	p := plikoAt(srv.URL)

	got, err := p.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://s3.pliko.pl/get/j77/a.zip" {
		t.Errorf("Unlock = %+v", got)
	}
	if logins.Load() != 1 || polls.Load() != 3 {
		t.Errorf("%d logins and %d polls, want one login and three polls", logins.Load(), polls.Load())
	}
	if len(p.jobs) != 0 {
		t.Errorf("a finished job is still kept: %v", p.jobs)
	}
}

func TestPlikoPicksUpTheJobOfAnEarlierTry(t *testing.T) {
	const link = "https://ddownload.com/abc123"
	var starts, polls atomic.Int32
	srv := plikoServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/download.php" {
			starts.Add(1)
			_, _ = io.WriteString(w, `{"success":false,"status":120,"msg":"Queued","job_id":"j9","retry_in_seconds":0,"progress_percent":"10"}`)
			return
		}
		if polls.Add(1) == 1 {
			_, _ = io.WriteString(w, `{"success":false,"status":121,"msg":"Downloading","job_id":"j9","retry_in_seconds":0,"progress_percent":"55"}`)
			return
		}
		_, _ = io.WriteString(w, `{"success":false,"status":0,"data":{"ready":true,"direct_url":"https://s3.pliko.pl/get/j9"}}`)
	})
	p := plikoAt(srv.URL)
	p.pollFor = 0

	_, err := p.Unlock(context.Background(), link)
	if err == nil || !strings.Contains(err.Error(), "still on its way to pliko.pl's server (10%)") {
		t.Fatalf("first Unlock = %v, want it to give up while the job runs", err)
	}
	p.pollFor = time.Minute
	got, err := p.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("second Unlock: %v", err)
	}
	if got.URL != "https://s3.pliko.pl/get/j9" || starts.Load() != 1 {
		t.Errorf("Unlock = %+v after %d starts, want the first job's link", got, starts.Load())
	}
}

func TestPlikoLogsInAgainWhenTheKeyIsRefused(t *testing.T) {
	var logins atomic.Int32
	srv := plikoServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"success":true,"status":0,"data":`+plikoAccountData+`}`)
	})
	p := plikoAt(srv.URL)
	p.key, p.keyUntil = "stale-key", time.Now().Add(time.Hour)

	if _, err := p.Account(context.Background()); err != nil {
		t.Fatalf("Account: %v", err)
	}
	if n := logins.Load(); n != 1 {
		t.Errorf("logged in %d times, want once after the refused key", n)
	}
}

func TestPlikoRenewsAKeyAboutToRunOut(t *testing.T) {
	var logins atomic.Int32
	srv := plikoServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"success":true,"status":0,"data":`+plikoAccountData+`}`)
	})
	p := plikoAt(srv.URL)
	p.key, p.keyUntil = plikoTestKey, time.Now().Add(-time.Second)

	if _, err := p.Account(context.Background()); err != nil {
		t.Fatalf("Account: %v", err)
	}
	if n := logins.Load(); n != 1 {
		t.Errorf("logged in %d times, want a fresh key", n)
	}
	if left := time.Until(p.keyUntil); left < 23*time.Hour || left > 24*time.Hour {
		t.Errorf("the new key is trusted for %v, want a day less the margin", left)
	}
}

func TestPlikoUnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"dead file", `{"success":false,"status":102,"msg":"File not found"}`, "link is probably dead (File not found)"},
		{"hoster", `{"success":false,"status":103,"msg":"Host offline"}`, "hoster is unavailable right now (Host offline)"},
		{"account", `{"success":false,"status":51,"msg":"No traffic"}`, "account cannot be used right now (No traffic)"},
		{"internal", `{"success":false,"status":901,"msg":"DB"}`, "internal error (DB)"},
		{"unknown", `{"success":false,"status":77}`, "refused with status 77"},
		{"no job", `{"success":false,"status":120}`, "answered without a job"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := plikoServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, c.body)
		})
		p := plikoAt(srv.URL)
		_, err := p.Unlock(context.Background(), "https://rapidgator.net/file/x")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if strings.Contains(msg, plikoTestKey) || strings.Contains(msg, plikoTestPass) {
			t.Errorf("%s: a secret leaked into %q", c.name, msg)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
		if len(p.jobs) != 0 {
			t.Errorf("%s: a refused job is kept: %v", c.name, p.jobs)
		}
	}
}

func TestPlikoHostsSkipsHostsNotWorkingAndKeepsTheirChunkCaps(t *testing.T) {
	srv := plikoServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/account.php" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"success":true,"status":0,"data":`+plikoAccountData+`}`)
	})
	p := plikoAt(srv.URL)

	hosts, err := p.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 4 || !hosts["rg.to"] || !hosts["ddl.to"] || hosts["katfile.com"] {
		t.Errorf("Hosts = %v", hosts)
	}
	for host, want := range map[string]int{"rapidgator.net": 4, "rg.to": 4, "ddownload.com": 1, "nitroflare.com": 1} {
		if got := p.HostLimit(host); got != want {
			t.Errorf("HostLimit(%s) = %d, want %d", host, got, want)
		}
	}
}

func TestPlikoAccountReadsTrafficAndTimeLeft(t *testing.T) {
	srv := plikoServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"success":true,"status":0,"data":`+plikoAccountData+`}`)
	})

	info, err := plikoAt(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "premium" || info.Traffic.LimitBytes != 10<<30 || info.Traffic.UsedBytes != 7<<30 {
		t.Errorf("Account = %+v, want premium with 7 of 10 GiB used", info)
	}
	if left := time.Until(info.ExpiresAt); left < 47*time.Hour || left > 48*time.Hour {
		t.Errorf("ExpiresAt is %v away, want two days", left)
	}
}

func TestPlikoAuthenticateReportsARefusedLogin(t *testing.T) {
	srv := plikoServer(t, nil, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("a call went out after a refused login: %s", r.URL.Path)
	})
	p := NewPliko(plikoTestUser, "wrong-password")
	p.base = srv.URL

	err := p.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "username or password was refused (Invalid login or password)") {
		t.Fatalf("Authenticate = %v, want the refused login", err)
	}
	if strings.Contains(err.Error(), "wrong-password") {
		t.Error("the password leaked into the error")
	}
}
