package xfs_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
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
	for action, sent := range map[string]bool{"http://site.example/": true, "http://other.example/": false} {
		posted := false
		hc := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.URL.Scheme != "https" {
				t.Errorf("%s: asked for %s", action, r.URL)
			}
			if r.Method == http.MethodPost {
				posted = true
				return respond(r, http.StatusOK, "", ""), nil
			}
			return respond(r, http.StatusOK, "", `<form method="POST" action="`+action+`"><input type="hidden" name="op" value="login"><input type="text" name="login"><input type="password" name="password"></form>`), nil
		})}
		_, err := xfs.NewClient(videoSite, "https://site.example", hc).SignIn(t.Context(), "user", "pass", nil)
		if err == nil || posted != sent {
			t.Errorf("%s: SignIn = %v, login sent = %v, want %v", action, err, posted, sent)
		}
	}
}

func TestASessionFollowsTheSiteOverHTTPSAlone(t *testing.T) {
	hc := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" {
			t.Errorf("asked for %s", r.URL)
		}
		if r.URL.Path != "/account" {
			return respond(r, http.StatusFound, "http://site.example/account", ""), nil
		}
		return respond(r, http.StatusOK, "", ""), nil
	})}
	c := xfs.NewClient(videoSite, "https://site.example", hc)
	_, _ = c.Account(t.Context(), c.Resume("xfss=abc"))
}
