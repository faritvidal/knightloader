package xfsapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const (
	moonCode = "4w2d4ghfqx1x"
	anonCode = "hezzn5rnz96u"
	moonLink = "https://moondl.com/" + moonCode
	anonLink = "https://anonfile.de/" + anonCode
)

func TestFileLinksOfEachSiteAreClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://moondl.com/4w2d4ghfqx1x":                                   moonLink,
		"https://moondl.com/4w2d4ghfqx1x/online-cinema.zip.html":            moonLink,
		"http://www.moondl.com/4W2D4GHFQX1X.html":                           moonLink,
		"https://anonfile.de/hezzn5rnz96u/kmk02620.md_.html":                anonLink,
		"https://anonfile.de/hezzn5rnz96u?ref=x":                            anonLink,
		"https://moondl.com/users/admin":                                    "",
		"https://moondl.com/premium/":                                       "",
		"https://moondl.com/4w2d4ghfqx1":                                    "",
		"https://moondl.com/d/4w2d4ghfqx1x":                                 "",
		"https://example.com/4w2d4ghfqx1x":                                  "",
		"ftp://anonfile.de/hezzn5rnz96u":                                    "",
		"https://anonfile.de/hezzn5rnz96u/kmk02620.md_.html/another/folder": "",
	} {
		got, ok := normalizeAny(raw)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func normalizeAny(raw string) (string, bool) {
	for _, s := range Sites {
		if link, ok := s.Normalize(raw); ok {
			return link, true
		}
	}
	return "", false
}

func TestResolvingAsksNothingAndKeepsToOneConnection(t *testing.T) {
	r := Resolver{Client: NewClient(Moondl, "http://127.0.0.1:1", http.DefaultClient)}
	res, err := r.Resolve(context.Background(), resolver.Request{URL: "https://www.moondl.com/4w2d4ghfqx1x/a.zip.html"})
	if err != nil || res.DirectURL != moonLink || res.Connections != 1 {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
	if !r.Match(moonLink) || r.Match(anonLink) {
		t.Error("MoonDL's resolver claims a link of another site, or none of its own")
	}
}

// site stands in for one of the sites, answering each op with a saved
// answer. free is the answer to the free download's first step, then is what
// download2 answers in turn, the last one for good.
type site struct {
	t    *testing.T
	srv  *httptest.Server
	code string

	mu    sync.Mutex
	free  string
	then  []string
	sent  []map[string]any
	image []byte
}

func newSite(t *testing.T, code, free string, then ...string) *site {
	s := &site{t: t, code: code, free: free, then: then}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *site) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/captchas/c.jpg" {
		_, _ = w.Write(s.image)
		return
	}
	var args map[string]any
	if r.Method != http.MethodPost || r.URL.Path != "/" || json.NewDecoder(r.Body).Decode(&args) != nil {
		http.Error(w, "not an op", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.sent = append(s.sent, args)
	name := "no-file.json"
	switch {
	case args["id"] != s.code:
	case args["op"] == "download1" && args["method_free"] == nil:
		name = "download0.json"
	case args["op"] == "download1":
		name = s.free
	case args["op"] == "download2":
		name = s.then[0]
		if len(s.then) > 1 {
			s.then = s.then[1:]
		}
	}
	s.mu.Unlock()
	if strings.HasPrefix(name, "{") {
		_, _ = w.Write([]byte(strings.ReplaceAll(name, "{SRV}", s.srv.URL)))
		return
	}
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		s.t.Error(err)
	}
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	_, _ = w.Write(b)
}

// last is the last op the site was sent.
func (s *site) last() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sent[len(s.sent)-1]
}

func (s *site) ops(op string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, a := range s.sent {
		if a["op"] == op {
			n++
		}
	}
	return n
}

// client reads s as site and keeps the waits it was asked to sit out.
func (s *site) client(site *Site, slept *[]time.Duration) *Client {
	c := NewClient(site, s.srv.URL, s.srv.Client())
	c.Sleep = func(_ context.Context, d time.Duration) error {
		*slept = append(*slept, d)
		return nil
	}
	return c
}

// answering returns an ask that answers every captcha with token and keeps
// what it was asked.
func answering(token string, asked *[]hoster.Captcha) func(context.Context, hoster.Captcha) (string, error) {
	return func(_ context.Context, c hoster.Captcha) (string, error) {
		*asked = append(*asked, c)
		return token, nil
	}
}

func TestAFreeDownloadAnswersTheRecaptchaAndSitsOutTheCountdown(t *testing.T) {
	s := newSite(t, moonCode, "download1-recaptcha.json", "download2.json")
	var slept []time.Duration
	var asked []hoster.Captcha
	l, err := s.client(Moondl, &slept).UnlockAsking(context.Background(), moonLink+"/a.zip.html", "", answering("tok", &asked))
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://file-07.anonfile.de:183/d/hiahqr2sm7hkzg3dzvzoygf6gmgck7ul5237o2hiln3j66xjydpp5pk2weck7tkcj7ro7tod/kmk02620.md_"; l.URL != want || l.Conns != 1 {
		t.Errorf("link = %+v, want %s over one connection", l, want)
	}
	want := hoster.Captcha{Kind: hoster.Recaptcha, SiteKey: "6LcMoonTestSiteKey", PageURL: moonLink}
	if len(asked) != 1 || asked[0].Kind != want.Kind || asked[0].SiteKey != want.SiteKey || asked[0].PageURL != want.PageURL {
		t.Errorf("asked %+v, want %+v", asked, want)
	}
	if len(slept) != 1 || slept[0] > 31*time.Second || slept[0] < 25*time.Second {
		t.Errorf("slept %v, want the rest of the 30 s countdown and a second", slept)
	}
	got := s.last()
	if got["op"] != "download2" || got["g-recaptcha-response"] != "tok" || got["rand"] != "lwrsuokxdg6vvxqboxmmt6kqudxcv7yhwkolmdhj3m" ||
		got["method_free"] != "Free Download" || got["id"] != moonCode {
		t.Errorf("download2 sent %v", got)
	}
}

func TestThePlainDigitCaptchaIsReadWithoutAskingAnyone(t *testing.T) {
	s := newSite(t, anonCode, "download1-digits.json", "download2.json")
	var slept []time.Duration
	var asked []hoster.Captcha
	l, err := s.client(Anonfile, &slept).UnlockAsking(context.Background(), anonLink, "", answering("never", &asked))
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 0 {
		t.Errorf("asked %+v for a captcha the page spells out", asked)
	}
	if got := s.last()["code"]; got != "3173" {
		t.Errorf("code = %v, want 3173", got)
	}
	if l.Name != "kmk02620.md_" || l.Size != 5878 {
		t.Errorf("link names %q of %d bytes", l.Name, l.Size)
	}
}

func TestAPictureCaptchaIsShownWithItsPicture(t *testing.T) {
	free := `{"view":"download1","countdown":"0","rand":"r1","method_free":"Free Download",
		"captcha":{"rand":"r1","html":"<img src=\"{SRV}/captchas/c.jpg\"><input name=\"code\">"},
		"file":{"file_code":"hezzn5rnz96u","file_name":"a.bin","dl_bytes":"10"}}`
	s := newSite(t, anonCode, free, "download2.json")
	s.image = []byte("JPEG")
	var slept []time.Duration
	var asked []hoster.Captcha
	if _, err := s.client(Anonfile, &slept).UnlockAsking(context.Background(), anonLink, "", answering("x7k2", &asked)); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0].Kind != hoster.Image || string(asked[0].Image) != "JPEG" {
		t.Errorf("asked %+v, want the picture", asked)
	}
	if got := s.last()["code"]; got != "x7k2" {
		t.Errorf("code = %v, want x7k2", got)
	}
}

func TestAWrongAnswerFetchesAFreshCaptcha(t *testing.T) {
	s := newSite(t, moonCode, "download1-recaptcha.json", "wrong-captcha.json", "download2.json")
	var slept []time.Duration
	var asked []hoster.Captcha
	if _, err := s.client(Moondl, &slept).UnlockAsking(context.Background(), moonLink, "", answering("tok", &asked)); err != nil {
		t.Fatal(err)
	}
	if n := s.ops("download2"); n != 2 {
		t.Fatalf("sent %d answers, want two", n)
	}
	// The refusal brings the next captcha, a plain one of digits.
	if got := s.last(); got["rand"] != "oineyrtorqoav3h2fhsabauumt4teqmom5qua46nw4" || got["code"] != "3771" {
		t.Errorf("second answer = %v, want the code of the captcha the refusal came with", got)
	}
}

func TestCaptchaAnswersTheSiteKeepsTurningDownFailTheDownload(t *testing.T) {
	s := newSite(t, moonCode, "download1-recaptcha.json", "wrong-captcha.json")
	var slept []time.Duration
	var asked []hoster.Captcha
	_, err := s.client(Moondl, &slept).UnlockAsking(context.Background(), moonLink, "", answering("tok", &asked))
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonCaptcha {
		t.Errorf("err = %v, want a captcha refusal", err)
	}
}

func TestTheWaitBetweenFreeDownloadsBecomesAWait(t *testing.T) {
	s := newSite(t, anonCode, "wait.json", "download2.json")
	var slept []time.Duration
	var asked []hoster.Captcha
	_, err := s.client(Anonfile, &slept).UnlockAsking(context.Background(), anonLink, "", answering("tok", &asked))
	var w *hoster.WaitError
	if !errors.As(err, &w) || w.Wait != 72*time.Second || w.Reason != core.ReasonLimit {
		t.Fatalf("err = %v, want a wait of 1 min 12 s", err)
	}
	if s.ops("download2") != 0 {
		t.Error("the download went on after the site asked for a wait")
	}
}

func TestAMissingFileIsGone(t *testing.T) {
	s := newSite(t, anonCode, "download1-digits.json", "download2.json")
	var slept []time.Duration
	c := s.client(Anonfile, &slept)
	if _, err := c.Unlock(context.Background(), "https://anonfile.de/abcdefabcdef", ""); !hoster.IsGone(err) {
		t.Errorf("err = %v, want gone", err)
	}
}

func TestASiteThatOnlyLetsSignedInAccountsDownloadRefusesTheDownload(t *testing.T) {
	s := newSite(t, anonCode, "sign-in.json", "download2.json")
	var slept []time.Duration
	var asked []hoster.Captcha
	_, err := s.client(Anonfile, &slept).UnlockAsking(context.Background(), anonLink, "", answering("tok", &asked))
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonAuth {
		t.Errorf("err = %v, want a refusal for want of a login", err)
	}
}

func TestAPasswordProtectedFileGoesWithTheDownloadPassword(t *testing.T) {
	free := `{"view":"download1","countdown":"0","rand":"r1","method_free":"Free Download",
		"file":{"file_code":"hezzn5rnz96u","file_name":"a.bin","dl_bytes":"10","pass_required":"1"}}`
	s := newSite(t, anonCode, free, "download2.json")
	var slept []time.Duration
	var asked []hoster.Captcha
	c := s.client(Anonfile, &slept)
	_, err := c.UnlockAsking(context.Background(), anonLink, "", answering("tok", &asked))
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonAuth {
		t.Errorf("without a password err = %v, want a refusal", err)
	}
	if _, err := c.UnlockAsking(context.Background(), anonLink, "sesam", answering("tok", &asked)); err != nil {
		t.Fatal(err)
	}
	if got := s.last()["password"]; got != "sesam" {
		t.Errorf("password = %v, want sesam", got)
	}
}

func TestTheLinkCheckerNamesSizesAndChecksEveryFile(t *testing.T) {
	InspectPause = 0
	s := newSite(t, moonCode, "download1-recaptcha.json", "download2.json")
	var slept []time.Duration
	r := Resolver{Client: s.client(Moondl, &slept)}
	got := r.Inspect(context.Background(), []string{moonLink, "https://moondl.com/abcdefabcdef", "https://example.com/x"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "online-cinema-realistic-poster-with-screen-popcorn-3d-glasses-seats-vector-illustration.zip", Size: 8566278},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}
