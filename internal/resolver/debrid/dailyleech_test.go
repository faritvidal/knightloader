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

// The bodies follow JDownloader's DailyleechCom.java and the live service:
// a cut of the live hosts.php, and the AUTH_KEY refusal it sends with 401.

const (
	dailyleechTestUser = "knight"
	dailyleechTestKey  = "test-api-key"
)

func dailyleechAt(base string) *DailyLeech {
	d := NewDailyLeech(dailyleechTestUser, dailyleechTestKey)
	d.base = base
	return d
}

// dailyleechServer checks the credentials in every API call and hands the
// endpoint and the decoded body to answer.
func dailyleechServer(t *testing.T, answer func(w http.ResponseWriter, endpoint string, body map[string]any, r *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/hosts.php" {
			answer(w, "hosts.php", nil, r)
			return
		}
		if r.Method != http.MethodPost || r.URL.RawQuery != "" {
			t.Errorf("%s %s?%s, want a POST without a query", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["apiusername"] != dailyleechTestUser || body["apikey"] != dailyleechTestKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"ok":false,"code":"AUTH_KEY","http":401,"message":"Invalid API username or API key."}`)
			return
		}
		answer(w, strings.TrimPrefix(r.URL.Path, "/v1/"), body, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDailyLeechUnlockSubmitsWaitsForTheJobAndTradesTheToken(t *testing.T) {
	orig := dailyleechPollEvery
	dailyleechPollEvery = time.Millisecond
	t.Cleanup(func() { dailyleechPollEvery = orig })

	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	var polls atomic.Int32
	srv := dailyleechServer(t, func(w http.ResponseWriter, endpoint string, body map[string]any, r *http.Request) {
		switch endpoint {
		case "submit.php":
			if links, _ := body["links"].([]any); len(links) != 1 || links[0] != link {
				t.Errorf("submitted %v, want the one link", body["links"])
			}
			if r.Header.Get("Idempotency-Key") == "" {
				t.Error("the submit carried no idempotency key")
			}
			_, _ = io.WriteString(w, `{"ok":true,"code":0,"data":{"job_id":"j-42"}}`)
		case "job.php":
			if body["job_id"] != "j-42" {
				t.Errorf("asked about job %v", body["job_id"])
			}
			if polls.Add(1) < 3 {
				_, _ = io.WriteString(w, `{"ok":true,"code":0,"data":{"state":"running","poll_after_seconds":0,"links":[{"state":"queued"}]}}`)
				return
			}
			_, _ = io.WriteString(w, `{"ok":true,"code":0,"data":{"state":"done","links":[{"state":"done","file":{"token":"ft-7"}}]}}`)
		case "file.php":
			if body["token"] != "ft-7" {
				t.Errorf("traded token %v", body["token"])
			}
			_, _ = io.WriteString(w, `{"ok":true,"code":0,"data":{"url":"https://dl3.dailyleech.com/f/ft-7/a.zip"}}`)
		default:
			t.Errorf("unexpected call: %s", endpoint)
		}
	})

	got, err := dailyleechAt(srv.URL).Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://dl3.dailyleech.com/f/ft-7/a.zip" {
		t.Errorf("Unlock = %+v, want the file URL", got)
	}
	if polls.Load() != 3 {
		t.Errorf("asked about the job %d times, want until it was done", polls.Load())
	}
}

func TestDailyLeechUnlockErrorsSayWhatWentWrong(t *testing.T) {
	orig := dailyleechPollEvery
	dailyleechPollEvery = time.Millisecond
	t.Cleanup(func() { dailyleechPollEvery = orig })

	cases := []struct {
		name   string
		submit string
		job    string
		want   string
	}{
		{"dead at submit", `{"ok":false,"code":"NO_GOOD_LINK","links":[{"state":"dead","code":"DEAD_LINK"}]}`, "", "link is probably dead"},
		{"unsupported at submit", `{"ok":false,"code":"NO_GOOD_LINK","links":[{"state":"unsupported"}]}`, "", "does not support this hoster"},
		{"rate", `{"ok":false,"code":"RATE","message":"Slow down"}`, "", "too many requests"},
		{"pending", `{"ok":false,"code":"PENDING_LIMIT"}`, "", "still being fetched"},
		{"free", `{"ok":false,"code":"FREE_ACCOUNT"}`, "", "has no premium"},
		{"quota in the job", `{"ok":true,"data":{"job_id":"j"}}`, `{"ok":true,"data":{"state":"failed","links":[{"state":"failed","code":"QUOTA","message":"Daily cap"}]}}`, "quota for this hoster is used up"},
		{"job code only", `{"ok":true,"data":{"job_id":"j"}}`, `{"ok":true,"data":{"state":"failed","code":"UNAVAILABLE","links":[{"state":"failed"}]}}`, "cannot fetch from this hoster right now"},
		{"unknown code", `{"ok":false,"code":"BODY_GUARD","message":"Blocked by guard"}`, "", "refused with BODY_GUARD: Blocked by guard"},
		{"no job", `{"ok":true,"data":{}}`, "", "answered without a job"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := dailyleechServer(t, func(w http.ResponseWriter, endpoint string, _ map[string]any, _ *http.Request) {
			switch endpoint {
			case "submit.php":
				_, _ = io.WriteString(w, c.submit)
			case "job.php":
				_, _ = io.WriteString(w, c.job)
			default:
				t.Errorf("%s: unexpected call %s", c.name, endpoint)
			}
		})
		_, err := dailyleechAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc123")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if strings.Contains(msg, dailyleechTestKey) {
			t.Errorf("%s: the key leaked into %q", c.name, msg)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestDailyLeechStopsWaitingWhenTheUnlockTimesOut(t *testing.T) {
	orig := dailyleechPollEvery
	dailyleechPollEvery = time.Millisecond
	t.Cleanup(func() { dailyleechPollEvery = orig })

	srv := dailyleechServer(t, func(w http.ResponseWriter, endpoint string, _ map[string]any, _ *http.Request) {
		if endpoint == "submit.php" {
			_, _ = io.WriteString(w, `{"ok":true,"data":{"job_id":"j"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true,"data":{"state":"running","links":[{"state":"running"}]}}`)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := dailyleechAt(srv.URL).Unlock(ctx, "https://1fichier.com/?abc123")
	if err == nil || !strings.Contains(err.Error(), "did not finish the link in time") {
		t.Fatalf("Unlock = %v, want it to give up when the time is over", err)
	}
}

func TestDailyLeechHostsTakesOnlineHostsOnly(t *testing.T) {
	srv := dailyleechServer(t, func(w http.ResponseWriter, _ string, _ map[string]any, _ *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"code":0,"data":{"hosts":[
			{"host":"keep2share.cc","online":true,"vip":true,"cap_bytes":3221225472,"cap_text":"3.0 GB","cap_files":25},
			{"host":"WWW.Turbobit.net","online":true,"vip":true,"cap_bytes":8589934592,"cap_text":"8.0 GB","cap_files":null},
			{"host":"filer.net","online":false,"vip":true,"cap_bytes":21474836480,"cap_text":"20.0 GB","cap_files":null},
			{"host":"broken","online":true}],"count":4,"stats":{}}}`)
	})

	hosts, err := dailyleechAt(srv.URL).Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if !hosts["keep2share.cc"] || !hosts["turbobit.net"] || hosts["filer.net"] || hosts["broken"] || len(hosts) != 2 {
		t.Errorf("Hosts = %v, want the two online hosters", hosts)
	}
}

func TestDailyLeechAccountReadsPremiumUntilInItsZone(t *testing.T) {
	srv := dailyleechServer(t, func(w http.ResponseWriter, endpoint string, _ map[string]any, _ *http.Request) {
		if endpoint != "me.php" {
			t.Errorf("unexpected call: %s", endpoint)
		}
		_, _ = io.WriteString(w, `{"ok":true,"code":0,"data":{"username":"knight","premium":true,
			"premium_until":"2027-02-01 07:00:00","quota":{"traffic_left_bytes":10737418240,"reset_in_seconds":3600,"hosts_used":[]}}}`)
	})

	info, err := dailyleechAt(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if want := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC); info.Tier != "premium" || !info.ExpiresAt.Equal(want) {
		t.Errorf("Account = %+v, want premium until %v", info, want)
	}
	if info.Traffic.Unlimited {
		t.Error("a metered quota read as unlimited")
	}
}

func TestDailyLeechAccountWithoutPremiumReadsFree(t *testing.T) {
	srv := dailyleechServer(t, func(w http.ResponseWriter, _ string, _ map[string]any, _ *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"code":0,"data":{"premium":false,"premium_until":null,"quota":null}}`)
	})

	info, err := dailyleechAt(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "free" || !info.ExpiresAt.IsZero() || info.Traffic.Unlimited {
		t.Errorf("Account = %+v, want free", info)
	}
}

func TestDailyLeechReportsARefusedKey(t *testing.T) {
	srv := dailyleechServer(t, func(w http.ResponseWriter, endpoint string, _ map[string]any, _ *http.Request) {
		t.Errorf("a call got through with a wrong key: %s", endpoint)
	})
	d := NewDailyLeech(dailyleechTestUser, "wrong-key")
	d.base = srv.URL

	_, err := d.Account(context.Background())
	if err == nil || !strings.Contains(err.Error(), "API username or API key was refused") {
		t.Fatalf("Account = %v, want the refused key", err)
	}
	if strings.Contains(err.Error(), "wrong-key") {
		t.Error("the key leaked into the error")
	}
}

func TestDailyLeechWithoutCredentialsAsksForThem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a request went out without credentials: %s", r.URL.Path)
	}))
	defer srv.Close()
	d := NewDailyLeech(" ", "")
	d.base = srv.URL

	if _, err := d.Account(context.Background()); err == nil || !strings.Contains(err.Error(), "API username and an API key are required") {
		t.Fatalf("Account = %v, want it to ask for both", err)
	}
}
