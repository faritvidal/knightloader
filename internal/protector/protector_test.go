package protector

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

func fixture(t *testing.T, name string, replace ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReplacer(replace...).Replace(string(b))
}

// toServer sends every request, whatever its host, to the test server.
type toServer struct {
	srv *httptest.Server
	err error
}

func (t toServer) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.err != nil {
		return nil, t.err
	}
	r := req.Clone(req.Context())
	u, _ := url.Parse(t.srv.URL)
	r.URL.Scheme, r.URL.Host = u.Scheme, u.Host
	r.Host = req.URL.Host
	resp, err := http.DefaultTransport.RoundTrip(r)
	if resp != nil {
		resp.Request = req
	}
	return resp, err
}

type asker struct {
	mu         sync.Mutex
	captchas   []hoster.Captcha
	answer     string
	captchaErr error
	passwords  []string
	asked      []bool
}

func (a *asker) Captcha(_ context.Context, _ string, c hoster.Captcha) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.captchas = append(a.captchas, c)
	return a.answer, a.captchaErr
}

func (a *asker) Password(_ context.Context, _, _ string, wrong bool) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, wrong)
	if len(a.passwords) == 0 {
		return "", errors.New("skipped")
	}
	pw := a.passwords[0]
	a.passwords = a.passwords[1:]
	return pw, nil
}

func opener(t *testing.T, h http.Handler, ask *asker) *Opener {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Opener{
		NewClient: func() *http.Client {
			jar, _ := cookiejar.New(nil)
			return &http.Client{Transport: toServer{srv: srv}, Jar: jar}
		},
		Ask: ask,
	}
}

func crypt(t *testing.T, plain string) string {
	t.Helper()
	key := []byte("1234567890123456")
	b := []byte(plain)
	for len(b)%aes.BlockSize != 0 {
		b = append(b, 0)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	cipher.NewCBCEncrypter(block, key).CryptBlocks(b, b)
	return base64.StdEncoding.EncodeToString(b)
}

func TestMatchKnowsBothProtectors(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://filecrypt.cc/Container/ABCDEF1234.html":          true,
		"https://www.filecrypt.co/Container/ABCDEF1234":           true,
		"https://filecrypt.cc/Container/ABCDEF1234.html?mirror=1": true,
		"https://filecrypt.cc/helpdesk.html":                      false,
		"https://www.keeplinks.org/p16/5f1c2a3b4d5e6":             true,
		"http://keeplinks.me/d/abc123":                            true,
		"https://www.keeplinks.org/login":                         false,
		"https://example.com/Container/ABCDEF1234.html":           false,
		"ftp://filecrypt.cc/Container/ABCDEF1234.html":            false,
	} {
		if got := Match(raw); got != want {
			t.Errorf("Match(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestFilecryptTriesTheGivenPasswordThenTheListThenAsks(t *testing.T) {
	var sent []string
	mux := http.NewServeMux()
	mux.HandleFunc("/Container/ABCDEF1234.html", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			sent = append(sent, r.PostForm.Get("password__"))
			if r.PostForm.Get("password__") == "typed" {
				_, _ = w.Write([]byte(fixture(t, "filecrypt_cnl.html", "CRYPTED", crypt(t, "https://example.com/a.rar\r\nhttps://example.com/b.rar"))))
				return
			}
		}
		_, _ = w.Write([]byte(fixture(t, "filecrypt_password.html")))
	})
	ask := &asker{passwords: []string{"typed"}}
	o := opener(t, mux, ask)
	o.Passwords = func() []string { return []string{"listed", "given"} }

	f, err := o.Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234", "given")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"given", "listed", "typed"}; !slices.Equal(sent, want) {
		t.Errorf("passwords sent %q, want %q", sent, want)
	}
	if !slices.Equal(ask.asked, []bool{true}) {
		t.Errorf("asked %v, want once and told the others were wrong", ask.asked)
	}
	if f.Password != "typed" || f.Title != "Example Folder" {
		t.Errorf("folder %+v", f)
	}
	if want := []string{"https://example.com/a.rar", "https://example.com/b.rar"}; !slices.Equal(f.Links, want) {
		t.Errorf("links %q, want %q", f.Links, want)
	}
}

func TestFilecryptStopsWhenThePasswordIsSkipped(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/Container/ABCDEF1234.html", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture(t, "filecrypt_password.html")))
	})
	_, err := opener(t, mux, &asker{}).Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234.html", "")
	if !errors.Is(err, ErrPassword) {
		t.Fatalf("err = %v, want ErrPassword", err)
	}
}

func TestFilecryptCircleCaptchaSendsTheClickedPoint(t *testing.T) {
	var form url.Values
	mux := http.NewServeMux()
	mux.HandleFunc("/captcha/circle.php", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("s") != "1" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nfake"))
	})
	mux.HandleFunc("/Container/ABCDEF1234.html", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			form = r.PostForm
			_, _ = w.Write([]byte(fixture(t, "filecrypt_cnl.html", "CRYPTED", crypt(t, "https://example.com/a.rar"))))
			return
		}
		_, _ = w.Write([]byte(fixture(t, "filecrypt_circle.html")))
	})
	ask := &asker{answer: `{"x":41,"y":17}`}
	f, err := opener(t, mux, ask).Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234.html", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ask.captchas) != 1 || ask.captchas[0].Kind != hoster.Click || !strings.HasPrefix(string(ask.captchas[0].Image), "\x89PNG") {
		t.Fatalf("captchas asked %+v", ask.captchas)
	}
	if form.Get("button.x") != "41" || form.Get("button.y") != "17" || form.Get("hash") != "7f3a" {
		t.Errorf("form sent %v", form)
	}
	if !slices.Equal(f.Links, []string{"https://example.com/a.rar"}) {
		t.Errorf("links %q", f.Links)
	}
}

func TestFilecryptWidgetCaptchasGoThroughTheAsker(t *testing.T) {
	for _, tc := range []struct {
		class, field string
		kind         hoster.CaptchaKind
	}{
		{"g-recaptcha", "g-recaptcha-response", hoster.Recaptcha},
		{"h-captcha", "h-captcha-response", hoster.HCaptcha},
		{"cf-turnstile", "cf-turnstile-response", hoster.Turnstile},
	} {
		t.Run(tc.class, func(t *testing.T) {
			var form url.Values
			mux := http.NewServeMux()
			mux.HandleFunc("/Container/ABCDEF1234.html", func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					_ = r.ParseForm()
					form = r.PostForm
					_, _ = w.Write([]byte(fixture(t, "filecrypt_cnl.html", "CRYPTED", crypt(t, "https://example.com/a.rar"))))
					return
				}
				_, _ = w.Write([]byte(fixture(t, "filecrypt_widget.html", "WIDGET", tc.class, "SITEKEY", "key-"+tc.class)))
			})
			ask := &asker{answer: "token"}
			if _, err := opener(t, mux, ask).Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234.html", ""); err != nil {
				t.Fatal(err)
			}
			c := ask.captchas[0]
			if c.Kind != tc.kind || c.SiteKey != "key-"+tc.class || c.PageURL != "https://filecrypt.cc/Container/ABCDEF1234.html" {
				t.Errorf("captcha asked %+v", c)
			}
			if form.Get(tc.field) != "token" {
				t.Errorf("form sent %v", form)
			}
		})
	}
}

func TestAPageThatNeedsABrowserFailsWithoutOne(t *testing.T) {
	cut := http.NewServeMux()
	cut.HandleFunc("/Container/ABCDEF1234.html", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture(t, "filecrypt_cutcaptcha.html")))
	})
	if _, err := opener(t, cut, &asker{}).Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234.html", ""); !errors.Is(err, ErrNoBrowser) {
		t.Errorf("cutcaptcha: err = %v, want ErrNoBrowser", err)
	}

	o := opener(t, http.NotFoundHandler(), &asker{})
	o.NewClient = func() *http.Client { return &http.Client{Transport: toServer{err: httpx.ErrBrowserCheck}} }
	for _, page := range []string{"https://filecrypt.cc/Container/ABCDEF1234.html", "https://www.keeplinks.org/p16/5f1c2a3b4d5e6"} {
		if _, err := o.Open(context.Background(), page, ""); !errors.Is(err, ErrNoBrowser) {
			t.Errorf("browser check on %s: err = %v, want ErrNoBrowser", page, err)
		}
	}
}

// browseTo stands in for the person bringing a page up in the browser: it
// checks that ready turns down each of waits and returns shown at the
// address at, or at the page asked for when at is empty.
func browseTo(t *testing.T, at, shown string, waits ...string) (Browser, *[]string) {
	t.Helper()
	var asked []string
	return func(_ context.Context, _, raw string, ready func(*url.URL, string) bool) (Browsed, func(), error) {
		asked = append(asked, raw)
		if at == "" {
			at = raw
		}
		u, _ := url.Parse(at)
		for _, w := range waits {
			if ready(u, w) {
				t.Errorf("ready accepted a page still waiting on the person: %.80q", w)
			}
		}
		if !ready(u, shown) {
			t.Errorf("ready turned down the page the person brought up")
		}
		return Browsed{URL: u, HTML: shown}, func() {}, nil
	}, &asked
}

func TestFilecryptCutcaptchaIsAnsweredInTheBrowser(t *testing.T) {
	cut := http.NewServeMux()
	cut.HandleFunc("/Container/ABCDEF1234.html", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture(t, "filecrypt_cutcaptcha.html")))
	})
	o := opener(t, cut, &asker{})
	cnl := fixture(t, "filecrypt_cnl.html", "CRYPTED", crypt(t, "https://example.com/a.rar"))
	var asked *[]string
	o.Browse, asked = browseTo(t, "", cnl, fixture(t, "filecrypt_cutcaptcha.html"))
	f, err := o.Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*asked, []string{"https://filecrypt.cc/Container/ABCDEF1234.html"}) {
		t.Errorf("browsed %q", *asked)
	}
	if !slices.Equal(f.Links, []string{"https://example.com/a.rar"}) {
		t.Errorf("links %q", f.Links)
	}
}

func TestABrowsedFolderOfSingleLinksIsHandedOver(t *testing.T) {
	o := opener(t, http.NotFoundHandler(), &asker{})
	o.NewClient = func() *http.Client { return &http.Client{Transport: toServer{err: httpx.ErrBrowserCheck}} }
	o.Browse, _ = browseTo(t, "", fixture(t, "filecrypt_links.html"), fixture(t, "filecrypt_circle.html"))
	_, err := o.Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234.html", "")
	if !errors.Is(err, ErrHandOver) || errors.Is(err, ErrNoBrowser) {
		t.Fatalf("err = %v, want ErrHandOver", err)
	}
}

func TestKeeplinksBehindTheBrowserCheckIsReadFromTheBrowser(t *testing.T) {
	o := opener(t, http.NotFoundHandler(), &asker{})
	o.NewClient = func() *http.Client { return &http.Client{Transport: toServer{err: httpx.ErrBrowserCheck}} }
	captcha := fixture(t, "keeplinks_captcha.html", "CAPTCHATYPE", "Tn", "CAPTCHA", "", "PASSWORD", "")
	var asked *[]string
	o.Browse, asked = browseTo(t, "", fixture(t, "keeplinks_unlocked.html"), fixture(t, "keeplinks_proceed.html"), captcha)
	f, err := o.Open(context.Background(), "http://keeplinks.me/p16/5f1c2a3b4d5e6", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*asked, []string{"https://www.keeplinks.org/p16/5f1c2a3b4d5e6"}) {
		t.Errorf("browsed %q", *asked)
	}
	if want := []string{"https://example.com/files/part1.rar", "https://example.com/files/part2.rar"}; !slices.Equal(f.Links, want) || f.Title != "Test folder" {
		t.Errorf("folder %+v", f)
	}
}

func TestKeeplinksCaptchaKnightLoaderCannotShowIsAnsweredInTheBrowser(t *testing.T) {
	h := keeplinksSite(t, `<div id="puzzle-captcha"></div>`, "", func(url.Values) bool { return false })
	o := opener(t, h, &asker{})
	o.Browse, _ = browseTo(t, "", fixture(t, "keeplinks_unlocked.html"))
	f, err := o.Open(context.Background(), "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Links) != 2 {
		t.Errorf("links %q", f.Links)
	}
}

func TestABrowsedKeeplinksPageThatMovedOnToTheHosterIsItsLink(t *testing.T) {
	o := opener(t, http.NotFoundHandler(), &asker{})
	o.NewClient = func() *http.Client { return &http.Client{Transport: toServer{err: httpx.ErrBrowserCheck}} }
	o.Browse, _ = browseTo(t, "https://hoster.example/file/part1.rar", "<html><body>part1.rar</body></html>")
	f, err := o.Open(context.Background(), "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.Links, []string{"https://hoster.example/file/part1.rar"}) {
		t.Errorf("links %q", f.Links)
	}
}

func TestFilecryptMissingFolderIsOffline(t *testing.T) {
	_, err := opener(t, http.NotFoundHandler(), &asker{}).Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234.html", "")
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("err = %v, want ErrOffline", err)
	}
}

func TestFilecryptPrefersTheDLCOverSingleLinks(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/Container/ABCDEF1234.html", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture(t, "filecrypt_cnl.html", `name="jk"`, `name="other"`)))
	})
	mux.HandleFunc("/DLC/d4e5f6.dlc", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("dlc-bytes"))
	})
	mux.HandleFunc("/Link/", func(w http.ResponseWriter, r *http.Request) {
		t.Error("a single link was fetched although the DLC opened")
	})
	o := opener(t, mux, &asker{})
	o.OpenDLC = func(_ context.Context, data []byte) ([]string, error) {
		if string(data) != "dlc-bytes" {
			t.Errorf("dlc %q", data)
		}
		return []string{"https://example.com/from-dlc.rar"}, nil
	}
	f, err := o.Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234.html", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.Links, []string{"https://example.com/from-dlc.rar"}) {
		t.Errorf("links %q", f.Links)
	}
}

func TestFilecryptFollowsEachLinkOnceToTheHoster(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/Container/ABCDEF1234.html", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture(t, "filecrypt_links.html")))
	})
	hits := map[string]int{}
	mux.HandleFunc("/Link/a1b2c3.html", func(w http.ResponseWriter, r *http.Request) {
		hits["a1b2c3"]++
		http.Redirect(w, r, "https://filecrypt.cc/index.php?Action=Go&id=a1", http.StatusFound)
	})
	mux.HandleFunc("/index.php", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://hoster.example/file/part1.rar", http.StatusFound)
	})
	mux.HandleFunc("/Link/d4e5f6.html", func(w http.ResponseWriter, r *http.Request) {
		hits["d4e5f6"]++
		_, _ = w.Write([]byte(`<script>top.location.href='https://filecrypt.cc/index.php?Action=Go&amp;id=d4';</script>`))
	})
	f, err := opener(t, mux, &asker{}).Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234.html", "")
	if err != nil {
		t.Fatal(err)
	}
	if hits["a1b2c3"] != 1 || hits["d4e5f6"] != 1 {
		t.Errorf("link pages fetched %v", hits)
	}
	if want := []string{"https://hoster.example/file/part1.rar", "https://hoster.example/file/part1.rar"}; !slices.Equal(f.Links, want) {
		t.Errorf("links %q, want %q", f.Links, want)
	}
}

func keeplinksSite(t *testing.T, captcha, password string, check func(url.Values) bool) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/coolcaptcha/captcha.php", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("\x89PNG\r\n\x1a\ncool"))
	})
	mux.HandleFunc("/p16/5f1c2a3b4d5e6", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(fixture(t, "keeplinks_proceed.html")))
			return
		}
		_ = r.ParseForm()
		if r.PostForm.Get("btnproceed") == "Click To Proceed" || !check(r.PostForm) {
			_, _ = w.Write([]byte(fixture(t, "keeplinks_captcha.html", "CAPTCHATYPE", "Tn", "CAPTCHA", captcha, "PASSWORD", password)))
			return
		}
		_, _ = w.Write([]byte(fixture(t, "keeplinks_links.html")))
	})
	return mux
}

func TestKeeplinksProceedsAndAnswersTheTurnstile(t *testing.T) {
	var sent url.Values
	h := keeplinksSite(t, `<div class="cf-turnstile" data-sitekey="0x4AAAA-test"></div>`, "", func(v url.Values) bool {
		sent = v
		return v.Get("cf-turnstile-response") == "token"
	})
	ask := &asker{answer: "token"}
	f, err := opener(t, h, ask).Open(context.Background(), "http://keeplinks.me/p16/5f1c2a3b4d5e6", "")
	if err != nil {
		t.Fatal(err)
	}
	if c := ask.captchas[0]; c.Kind != hoster.Turnstile || c.SiteKey != "0x4AAAA-test" || c.PageURL != "https://www.keeplinks.org/p16/5f1c2a3b4d5e6" {
		t.Errorf("captcha asked %+v", c)
	}
	if sent.Get("captchatype") != "Tn" {
		t.Errorf("form sent %v", sent)
	}
	if want := []string{"https://example.com/files/part1.rar", "https://example.com/files/part2.rar"}; !slices.Equal(f.Links, want) {
		t.Errorf("links %q, want %q", f.Links, want)
	}
}

func TestKeeplinksPictureCaptchaAndPassword(t *testing.T) {
	h := keeplinksSite(t,
		`<img src="https://www.keeplinks.org/coolcaptcha/captcha.php" alt="captcha"><input type="text" name="captcha_cool">`,
		`<input type="password" name="password">`,
		func(v url.Values) bool { return v.Get("captcha_cool") == "kq7x" && v.Get("password") == "secret" })
	ask := &asker{answer: "kq7x", passwords: []string{"secret"}}
	o := opener(t, h, ask)
	o.Passwords = func() []string { return []string{"wrong"} }
	f, err := o.Open(context.Background(), "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ask.captchas) != 2 || ask.captchas[0].Kind != hoster.Image {
		t.Errorf("captchas asked %+v", ask.captchas)
	}
	if f.Password != "secret" || len(f.Links) != 2 {
		t.Errorf("folder %+v", f)
	}
}

// keeplinksUnlocking answers a right captcha and password the way Keeplinks
// does: a redirect back to the page with a cookie whose name net/http turns
// down, and the links only for a request that carries it.
func keeplinksUnlocking(t *testing.T) http.Handler {
	t.Helper()
	const unlocked = "flag[5f1c2a3b4d5e6]=1"
	mux := http.NewServeMux()
	mux.HandleFunc("/coolcaptcha/captcha.php", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("\x89PNG\r\n\x1a\ncool"))
	})
	mux.HandleFunc("/p16/5f1c2a3b4d5e6", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Cookie"), unlocked) {
			_, _ = w.Write([]byte(fixture(t, "keeplinks_unlocked.html")))
			return
		}
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(fixture(t, "keeplinks_proceed.html")))
			return
		}
		_ = r.ParseForm()
		if r.PostForm.Get("captcha_cool") == "kq7x" && r.PostForm.Get("password") == "secret" {
			w.Header().Add("Set-Cookie", unlocked)
			http.Redirect(w, r, "/p16/5f1c2a3b4d5e6", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(fixture(t, "keeplinks_captcha.html", "CAPTCHATYPE", "Cool",
			"CAPTCHA", `<img src="https://www.keeplinks.org/coolcaptcha/captcha.php"><input type="text" name="captcha_cool">`,
			"PASSWORD", `<input type="password" name="password">`)))
	})
	return mux
}

func TestKeeplinksFolderOpensBehindItsUnlockCookie(t *testing.T) {
	ask := &asker{answer: "kq7x", passwords: []string{"secret"}}
	f, err := opener(t, keeplinksUnlocking(t), ask).Open(context.Background(), "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ask.asked, []bool{false}) {
		t.Errorf("password asks %v, want one", ask.asked)
	}
	if f.Password != "secret" || len(f.Links) == 0 {
		t.Errorf("folder %+v", f)
	}
}

func TestKeeplinksReadsTheTitleAndLeavesCommentedLinksOut(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/p16/5f1c2a3b4d5e6", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture(t, "keeplinks_unlocked.html")))
	})
	f, err := opener(t, mux, &asker{}).Open(context.Background(), "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://example.com/files/part1.rar", "https://example.com/files/part2.rar"}; !slices.Equal(f.Links, want) {
		t.Errorf("links %q, want %q", f.Links, want)
	}
	if f.Title != "Test folder" {
		t.Errorf("title %q, want Test folder", f.Title)
	}
}

func TestKeeplinksFolderWithoutLinksIsEmpty(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/p16/5f1c2a3b4d5e6", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture(t, "keeplinks_unlocked.html", `<lable class="numlive`, `<span class="gone`)))
	})
	_, err := opener(t, mux, &asker{}).Open(context.Background(), "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "")
	if !errors.Is(err, ErrEmpty) {
		t.Fatalf("err %v, want ErrEmpty", err)
	}
}

func TestKeeplinksPageWithoutALinkBoxNeedsABrowser(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/p16/5f1c2a3b4d5e6", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture(t, "keeplinks_unlocked.html", `LIVE <strong>LINK</strong>`, "", `<lable class="numlive`, `<span class="gone`)))
	})
	_, err := opener(t, mux, &asker{}).Open(context.Background(), "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "")
	if !errors.Is(err, ErrNoBrowser) {
		t.Fatalf("err %v, want ErrNoBrowser", err)
	}
}

func TestKeeplinksSkippedCaptchaEndsTheOpen(t *testing.T) {
	h := keeplinksSite(t, `<div class="h-captcha" data-sitekey="hc-test"></div>`, "", func(url.Values) bool { return true })
	_, err := opener(t, h, &asker{captchaErr: errors.New("skipped")}).Open(context.Background(), "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "")
	if !errors.Is(err, ErrCaptcha) {
		t.Fatalf("err = %v, want ErrCaptcha", err)
	}
}

func TestKeeplinksMissingLinkIsOffline(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/p16/5f1c2a3b4d5e6", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture(t, "keeplinks_offline.html")))
	})
	_, err := opener(t, mux, &asker{}).Open(context.Background(), "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "")
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("err = %v, want ErrOffline", err)
	}
}

func TestFilecryptBehindTheBrowserCheckIsReadFromTheBrowser(t *testing.T) {
	cnl := fixture(t, "filecrypt_cnl.html", "CRYPTED", crypt(t, "https://example.com/a.rar"))
	o := opener(t, http.NotFoundHandler(), &asker{})
	o.NewClient = func() *http.Client { return &http.Client{Transport: toServer{err: httpx.ErrBrowserCheck}} }
	closed := false
	o.Browse = func(_ context.Context, host, raw string, ready func(*url.URL, string) bool) (Browsed, func(), error) {
		if host != "filecrypt.cc" || raw != "https://filecrypt.cc/Container/ABCDEF1234.html" {
			t.Errorf("browsed %s at %s", host, raw)
		}
		u, _ := url.Parse(raw)
		if ready(u, fixture(t, "filecrypt_circle.html")) {
			t.Error("the captcha page counted as the folder")
		}
		if !ready(u, cnl) {
			t.Error("the folder did not count as ready")
		}
		return Browsed{URL: u, HTML: cnl}, func() { closed = true }, nil
	}
	f, err := o.Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.Links, []string{"https://example.com/a.rar"}) || f.Title != "Example Folder" || !closed {
		t.Errorf("folder %+v, browser closed %v", f, closed)
	}
}

func TestABrowsedFolderThatIsGoneIsOffline(t *testing.T) {
	gone := fixture(t, "filecrypt_notfound.html")
	o := opener(t, http.NotFoundHandler(), &asker{})
	o.NewClient = func() *http.Client { return &http.Client{Transport: toServer{err: httpx.ErrBrowserCheck}} }
	o.Browse = func(_ context.Context, _, raw string, ready func(*url.URL, string) bool) (Browsed, func(), error) {
		u, _ := url.Parse(raw)
		if !ready(u, gone) {
			t.Error("the browser kept waiting on Filecrypt's not found page")
		}
		return Browsed{URL: u, HTML: gone}, func() {}, nil
	}
	_, err := o.Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234.html", "")
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("err = %v, want ErrOffline", err)
	}
}

func TestABrowsedFolderWithOnlyADLCFetchesItInTheBrowser(t *testing.T) {
	page := fixture(t, "filecrypt_cnl.html", `name="jk"`, `name="other"`)
	o := opener(t, http.NotFoundHandler(), &asker{})
	o.NewClient = func() *http.Client { return &http.Client{Transport: toServer{err: httpx.ErrBrowserCheck}} }
	o.OpenDLC = func(_ context.Context, data []byte) ([]string, error) {
		return []string{"https://example.com/" + string(data)}, nil
	}
	o.Browse = func(_ context.Context, _, raw string, _ func(*url.URL, string) bool) (Browsed, func(), error) {
		u, _ := url.Parse(raw)
		fetch := func(_ context.Context, raw string) ([]byte, error) {
			if raw != "https://filecrypt.cc/DLC/d4e5f6.dlc" {
				t.Errorf("fetched %s", raw)
			}
			return []byte("dlc.rar"), nil
		}
		return Browsed{URL: u, HTML: page, Fetch: fetch}, func() {}, nil
	}
	f, err := o.Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF1234.html", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.Links, []string{"https://example.com/dlc.rar"}) {
		t.Errorf("links %q", f.Links)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// withHoster has o's clients answer requests for hoster.example with page and
// returns the count of them.
func withHoster(o *Opener, page string) *int {
	asks := 0
	first := o.NewClient
	o.NewClient = func() *http.Client {
		hc := first()
		next := hc.Transport
		hc.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			if req.URL.Hostname() != "hoster.example" {
				return next.RoundTrip(req)
			}
			asks++
			return &http.Response{
				StatusCode: http.StatusOK, Header: http.Header{}, Request: req,
				Body: io.NopCloser(strings.NewReader(page)),
			}, nil
		})
		return hc
	}
	return &asks
}

func TestAKeeplinksPageThatMovedOnIsItsLinkAndGetsNoPassword(t *testing.T) {
	o := opener(t, http.RedirectHandler("https://hoster.example/file/1", http.StatusFound), &asker{})
	o.Passwords = func() []string { return []string{"secret"} }
	asks := withHoster(o, `<form id="frmprotect" method="post"><input name="password"></form>`)
	f, err := o.Open(context.Background(), "https://www.keeplinks.org/p16/5f1c2a3b4d5e6", "")
	if err != nil || !slices.Equal(f.Links, []string{"https://hoster.example/file/1"}) {
		t.Errorf("opened into %v (%v), want the address the link moved on to", f.Links, err)
	}
	if *asks != 1 {
		t.Errorf("the other site was asked %d times, want only the redirect to it", *asks)
	}
}

func TestAFormThatLeadsOffTheProtectorIsNotSent(t *testing.T) {
	const form = `<p>Password required</p><form method="post" action="https://hoster.example/take"><input name="password__"></form>`
	o := opener(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, form) }), &asker{})
	o.Passwords = func() []string { return []string{"secret"} }
	asks := withHoster(o, "")
	if _, err := o.Open(context.Background(), "https://filecrypt.cc/Container/ABCDEF0123.html", ""); !errors.Is(err, ErrNoBrowser) {
		t.Errorf("got %v, want the page handed to the browser", err)
	}
	if *asks != 0 {
		t.Error("the form went to another site")
	}
}

func TestFilecryptIsReadEncryptedHoweverItWasLinked(t *testing.T) {
	u, _ := url.Parse("http://filecrypt.cc/Container/ABCDEF0123")
	if got, want := fcPage(u), "https://filecrypt.cc/Container/ABCDEF0123.html"; got != want {
		t.Errorf("the folder is read at %s, want %s", got, want)
	}
}

func TestAProtectorPageDoesNotLeadIntoTheHomeNetwork(t *testing.T) {
	asked := false
	lan := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer lan.Close()
	ses := &session{hc: DefaultClient()}
	base, _ := url.Parse("https://filecrypt.cc/Container/ABCDEF0123.html")
	if _, err := ses.get(context.Background(), lan.URL); !errors.Is(err, httpx.ErrRefused) {
		t.Errorf("a page address: %v, want it refused", err)
	}
	if _, err := ses.image(context.Background(), base, lan.URL+"/captcha/1.png"); !errors.Is(err, httpx.ErrRefused) {
		t.Errorf("a captcha picture: %v, want it refused", err)
	}
	if asked {
		t.Error("a server at home was asked")
	}
}

func TestProtectorsGoWhereHosterTrafficGoes(t *testing.T) {
	asked := false
	proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer proxy.Close()
	u, _ := url.Parse(proxy.URL)
	httpx.SetClassProxy(httpx.ClassHosters, u)
	t.Cleanup(func() { httpx.SetClassProxy(httpx.ClassHosters, nil) })
	resp, err := DefaultClient().Get("http://filecrypt.invalid/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !asked {
		t.Error("the request went past the proxy of the hoster traffic")
	}
}
