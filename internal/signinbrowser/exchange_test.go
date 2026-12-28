package signinbrowser

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/sitelogin"
)

func hosterSite() sitelogin.Site {
	return sitelogin.Hoster("hosters", "Hosters", "files.example", "https://files.example/", []string{"files.example"})
}

func openHosters(t *testing.T) (*harness, *fakeChromium) {
	t.Helper()
	h := newHarness(t)
	if err := h.m.Open(context.Background(), hosterSite(), 800, 600, 1); err != nil {
		t.Fatal(err)
	}
	f := h.browser(t, 0)
	f.waitFor(t, "the start page", method("S-T1", "Page.navigate"))
	return h, f
}

func paused(id, rawurl string, headers map[string]string) map[string]any {
	return map[string]any{"requestId": id, "frameId": "T1", "resourceType": "XHR",
		"request": map[string]any{"url": rawurl, "method": "GET", "headers": headers}}
}

func answered(ev map[string]any, status int, headers ...map[string]string) map[string]any {
	ev["responseStatusCode"] = status
	ev["responseHeaders"] = headers
	return ev
}

func TestAnExchangeIsSentFromThePageWithItsCookiesBothWays(t *testing.T) {
	h, f := openHosters(t)
	f.setCookies(cookie(".files.example", "cf_clearance", "PASS"), cookie(".other.example", "x", "y"))
	var expr string
	f.answerWith(func(e string) any {
		expr = e
		return map[string]any{"status": 200, "url": "https://files.example/abc", "cut": false,
			"headers": [][]string{{"content-type", "text/html"}, {"content-encoding", "br"}},
			"body":    base64.StdEncoding.EncodeToString([]byte("<html>file</html>"))}
	})
	req, _ := http.NewRequest(http.MethodPost, "https://files.example/abc", strings.NewReader("op=download1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "lang=english")
	req.Header.Set("User-Agent", "KnightLoader")

	resp, err := h.m.Exchange(context.Background(), "hosters", req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "<html>file</html>" || resp.Header.Get("Content-Encoding") != "" {
		t.Errorf("answer = %d %q %v", resp.StatusCode, body, resp.Header)
	}
	if got := resp.Header.Values("Set-Cookie"); len(got) != 1 || !strings.HasPrefix(got[0], "cf_clearance=PASS") {
		t.Errorf("Set-Cookie = %v, want the browser's cookie for the host alone", got)
	}
	for _, want := range []string{`"https://files.example/abc"`, `"POST"`, exchangeHeader, base64.StdEncoding.EncodeToString([]byte("op=download1")), "application/x-www-form-urlencoded"} {
		if !strings.Contains(expr, want) {
			t.Errorf("the page's fetch lacks %s: %s", want, expr)
		}
	}
	made := f.waitFor(t, "a script world of its own", method("S-T1", "Page.createIsolatedWorld"))
	ran := f.waitFor(t, "the fetch", method("S-T1", "Runtime.evaluate"))
	if made.params["frameId"] != "T1" || ran.params["contextId"] != float64(7) {
		t.Errorf("the fetch ran in the page's own script world: %v, %v", made.params, ran.params["contextId"])
	}
	if strings.Contains(expr, "KnightLoader") {
		t.Error("the page was told to send KnightLoader's own user agent")
	}
	set := f.waitFor(t, "the request's cookies", method("", "Storage.setCookies"))
	if cs, _ := set.params["cookies"].([]any); len(cs) != 1 || cs[0].(map[string]any)["name"] != "lang" {
		t.Errorf("cookies set = %v", set.params)
	}
}

func TestARedirectComesBackUnfollowed(t *testing.T) {
	h, f := openHosters(t)
	f.answerWith(func(expr string) any {
		token := regexp.MustCompile(exchangeHeader + `":"(\w+)"`).FindStringSubmatch(expr)[1]
		f.emit("", "Fetch.requestPaused", paused("job-1.0", "https://files.example/abc", map[string]string{"Accept": "*/*", exchangeHeader: token}))
		f.waitFor(t, "the request let on", method("", "Fetch.continueRequest"))
		f.emit("", "Fetch.requestPaused", answered(paused("job-1.0", "https://files.example/abc", map[string]string{"Accept": "*/*"}), 302,
			map[string]string{"name": "location", "value": "//dl3.files.example/d/abc/file.zip"}))
		f.waitFor(t, "the redirect held", method("", "Fetch.failRequest"))
		return map[string]any{"error": "TypeError: Failed to fetch"}
	})
	req, _ := http.NewRequest(http.MethodGet, "https://files.example/abc", nil)

	resp, err := h.m.Exchange(context.Background(), "hosters", req)
	if err != nil {
		t.Fatal(err)
	}
	if loc := resp.Header.Get("Location"); resp.StatusCode != http.StatusFound || loc != "https://dl3.files.example/d/abc/file.zip" {
		t.Errorf("answer = %d to %q, want a redirect to the download server", resp.StatusCode, loc)
	}
	cont := f.waitFor(t, "the request let on", method("", "Fetch.continueRequest"))
	if cont.params["interceptResponse"] != true {
		t.Error("the answer was not paused")
	}
	for _, hd := range cont.params["headers"].([]any) {
		if strings.EqualFold(hd.(map[string]any)["name"].(string), exchangeHeader) {
			t.Error("the mark reached the site")
		}
	}
}

func TestAnExchangesAnswerThatIsNoRedirectGoesOn(t *testing.T) {
	h, f := openHosters(t)
	f.answerWith(func(expr string) any {
		token := regexp.MustCompile(exchangeHeader + `":"(\w+)"`).FindStringSubmatch(expr)[1]
		f.emit("", "Fetch.requestPaused", paused("job-2.0", "https://files.example/abc", map[string]string{exchangeHeader: token}))
		f.waitFor(t, "the request let on", method("", "Fetch.continueRequest"))
		f.emit("", "Fetch.requestPaused", answered(paused("job-2.0", "https://files.example/abc", nil), 200))
		f.waitFor(t, "the answer let on", method("", "Fetch.continueResponse"))
		return map[string]any{"status": 200, "headers": [][]string{}, "body": ""}
	})
	req, _ := http.NewRequest(http.MethodGet, "https://files.example/abc", nil)
	resp, err := h.m.Exchange(context.Background(), "hosters", req)
	if err != nil || resp.StatusCode != 200 {
		t.Errorf("answer = %v, %v", resp, err)
	}
}

func TestAFailedExchangeSaysWhy(t *testing.T) {
	h, f := openHosters(t)
	f.answerWith(func(string) any { return map[string]any{"error": "TypeError: Failed to fetch"} })
	req, _ := http.NewRequest(http.MethodGet, "https://files.example/abc", nil)
	if _, err := h.m.Exchange(context.Background(), "hosters", req); err == nil || !strings.Contains(err.Error(), "Failed to fetch") {
		t.Errorf("err = %v", err)
	}
	if _, err := h.m.Exchange(context.Background(), "patreon", req); !errors.Is(err, ErrNotOpen) {
		t.Errorf("another site's window: err = %v, want ErrNotOpen", err)
	}
}

func TestAPagesOwnRequestIsNoExchange(t *testing.T) {
	h, f := openHosters(t)
	f.emit("", "Fetch.requestPaused", paused("job-9.0", "https://files.example/abc", map[string]string{exchangeHeader: "made up"}))
	f.waitFor(t, "the request let on", method("", "Fetch.continueRequest"))
	s := h.m.current()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.exchangeOf) != 0 {
		t.Errorf("the page's request is kept as an exchange: %v", s.exchangeOf)
	}
}
