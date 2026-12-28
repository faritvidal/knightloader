package yetishare

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func respond(r *http.Request, status int, location, body string) *http.Response {
	h := http.Header{"Content-Type": {"text/html"}}
	if location != "" {
		h.Set("Location", location)
	}
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

func TestALoginStaysOnTheSitesEncryptedPages(t *testing.T) {
	for action, sent := range map[string]bool{"http://site.example/account/login": true, "http://other.example/": false} {
		posted := false
		hc := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.URL.Scheme != "https" {
				t.Errorf("%s: asked for %s", action, r.URL)
			}
			if r.Method == http.MethodPost {
				posted = true
				return respond(r, http.StatusOK, "", ""), nil
			}
			return respond(r, http.StatusOK, "", `<form method="POST" action="`+action+`"><input type="text" name="username"><input type="password" name="password"></form>`), nil
		})}
		_, _, err := NewClient(devdrive, "https://site.example", hc).SignIn(t.Context(), "user", "pass", nil)
		if err == nil || posted != sent {
			t.Errorf("%s: SignIn = %v, login sent = %v, want %v", action, err, posted, sent)
		}
	}
}

func TestAKeptSessionIsNotSentUnencrypted(t *testing.T) {
	s := NewClient(devdrive, "https://site.example", http.DefaultClient).Resume("PHPSESSID=abc")
	if got := s.Cookies(); got != "PHPSESSID=abc" {
		t.Errorf("the session is %q over https", got)
	}
	if got := s.jar.Cookies(&url.URL{Scheme: "http", Host: "site.example", Path: "/"}); len(got) > 0 {
		t.Errorf("an unencrypted request carries %v", got)
	}
}
