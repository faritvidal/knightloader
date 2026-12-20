package debrid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The bodies are the ones premium.to's API page prints.

const (
	premiumtoTestUser = "ab12cd34"
	premiumtoTestKey  = "0123456789abcdef0123456789abcdef"
)

func premiumtoAt(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) *PremiumTo {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("userid") != premiumtoTestUser || q.Get("apikey") != premiumtoTestKey {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"code":401,"message":"Invalid API authentication"}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	p := NewPremiumTo(premiumtoTestUser, premiumtoTestKey)
	p.base = srv.URL
	return p
}

func premiumtoJSON(body string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}
}

func TestPremiumToHostsTakesTheDomainsOnly(t *testing.T) {
	p := premiumtoAt(t, premiumtoJSON(`{"code":200,"hosts":["uploaded.net","filer.net","1fichier.com","rapidgator.net","usenet"]}`))
	hosts, err := p.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 4 || !hosts["rapidgator.net"] || hosts["usenet"] {
		t.Errorf("Hosts = %v, want the four domains", hosts)
	}
}

func TestPremiumToUnlockHandsOnTheRedirectTarget(t *testing.T) {
	const link = "https://rapidgator.net/file/abc"
	p := premiumtoAt(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/getfile.php" || r.URL.Query().Get("link") != link {
			t.Errorf("got %s?%s, want getfile.php with the link", r.URL.Path, r.URL.RawQuery)
		}
		http.Redirect(w, r, "https://srv7.premium.to/dl/9f8e7d/file.rar", http.StatusFound)
	})
	got, err := p.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://srv7.premium.to/dl/9f8e7d/file.rar" {
		t.Errorf("URL = %q, want the redirect target", got.URL)
	}
}

func TestPremiumToUnlockRefusesAFileThatNeedsTheKey(t *testing.T) {
	p := premiumtoAt(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.WriteString(w, "file bytes")
	})
	_, err := p.Unlock(context.Background(), "https://rapidgator.net/file/abc")
	if err == nil || !strings.Contains(err.Error(), "API key") {
		t.Fatalf("err = %v, want the refusal to hand the key to the engine", err)
	}
	if strings.Contains(err.Error(), premiumtoTestKey) {
		t.Errorf("the error %q shows the key", err)
	}
}

func TestPremiumToUnlockNamesTheRefusal(t *testing.T) {
	cases := map[string]string{
		`{"code":402,"message":"Filehost is not supported"}`:                                 "does not support this hoster",
		`{"code":403,"message":"Not enough traffic"}`:                                        "not enough traffic",
		`{"code":404,"message":"File not found"}`:                                            "probably dead",
		`{"code":500,"message":"Currently no available premium acccount for this filehost"}`: "no premium account",
	}
	for body, want := range cases {
		p := premiumtoAt(t, premiumtoJSON(body))
		_, err := p.Unlock(context.Background(), "https://rapidgator.net/file/abc")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want it to say %q", body, err, want)
		}
	}
}

func TestPremiumToWrongKeyFailsAuthenticate(t *testing.T) {
	p := premiumtoAt(t, premiumtoJSON(`{"code":200,"traffic":1,"specialtraffic":0}`))
	p.key = "ffffffffffffffffffffffffffffffff"
	err := p.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "refused") || strings.Contains(err.Error(), p.key) {
		t.Errorf("Authenticate = %v, want the key refused without showing it", err)
	}
}

func TestPremiumToAccountIsPremiumWhileTrafficIsLeft(t *testing.T) {
	p := premiumtoAt(t, premiumtoJSON(`{"code":200,"traffic":1234,"specialtraffic":1234}`))
	info, err := p.Account(context.Background())
	if err != nil || info.Tier != "premium" {
		t.Errorf("Account = %+v, %v, want premium", info, err)
	}
	p = premiumtoAt(t, premiumtoJSON(`{"code":200,"traffic":0,"specialtraffic":0}`))
	info, err = p.Account(context.Background())
	if err != nil || info.Tier != "free" {
		t.Errorf("Account = %+v, %v, want free without traffic", info, err)
	}
}
