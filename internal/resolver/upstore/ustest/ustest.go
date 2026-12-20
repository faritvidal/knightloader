// Package ustest is a stand-in for Upstore: the file pages, the steps of a
// free download, the sign-in with its picture captcha, the download
// statistics and the premium download. The pages keep the markup of
// Upstore's own, cut down to what a client reads.
package ustest

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Account is one account the server knows.
type Account struct {
	Email    string
	Password string
	// Premium is a plan that runs until Until, or for good with Eternal.
	Premium bool
	Eternal bool
	Until   time.Time
	// UsedGB of DailyGB are the traffic of the last day.
	UsedGB, DailyGB float64
	// Direct sends a premium download straight to the file.
	Direct bool
	// LimitReached is a premium account that used up the day's traffic.
	LimitReached bool
}

// File is one file the server holds. Size is written as the page writes it.
type File struct {
	Name        string
	Size        string
	PremiumOnly bool
}

const (
	// Token is the one hCaptcha answer a free download takes.
	Token = "hcaptcha-answer"
	// SiteKey is the hCaptcha the free download page shows.
	SiteKey = "10000000-ffff-ffff-ffff-000000000001"
	// LoginAnswer is the text of the sign-in's picture captcha.
	LoginAnswer = "4821"
	// Countdown is the free download's countdown in the page's seconds.
	Countdown = 60
	// Picture is the sign-in captcha's picture.
	Picture = "GIF89a-sign-in"
)

const (
	formH  = "a1b2c3d4e5"
	termsT = "1797000123"
	termsH = "f6e5d4c3b2"
	stepC  = "1797000180"
	stepH  = "a1b2c3d4e5f6e5d4c3b20f9e8d7c6b"
)

// Server answers for the accounts and files it was given.
type Server struct {
	*httptest.Server

	mu       sync.Mutex
	accounts map[string]*Account
	files    map[string]File
	sessions map[string]string
	nextID   int
	// loginCaptcha makes the sign-in ask for the picture captcha.
	loginCaptcha bool
	// waits is how many free downloads still get a pause of waitMinutes.
	waits, waitMinutes int
	daily              bool
	signIns            int
	termsAsked         int
}

// New starts a server that closes when the test ends.
func New(t *testing.T) *Server {
	s := &Server{accounts: map[string]*Account{}, files: map[string]File{}, sessions: map[string]string{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// AddAccount lets a.Email in with a.Password.
func (s *Server) AddAccount(a Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[a.Email] = &a
}

// Add puts f under id and returns its link as Upstore writes it.
func (s *Server) Add(id string, f File) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[id] = f
	return "https://upstore.net/" + id
}

// LoginCaptcha makes every sign-in ask for the picture captcha.
func (s *Server) LoginCaptcha() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loginCaptcha = true
}

// PauseFree makes the next n free downloads wait minutes first.
func (s *Server) PauseFree(n, minutes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waits, s.waitMinutes = n, minutes
}

// DailyLimit turns every free download away for the day.
func (s *Server) DailyLimit() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.daily = true
}

// SignOut forgets every session.
func (s *Server) SignOut() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = map[string]string{}
}

// SignIns is how many sign-ins went through.
func (s *Server) SignIns() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signIns
}

// Link is the download link the server hands out for id.
func (s *Server) Link(id string) string { return s.URL + "/l/" + id + "/file" }

func (s *Server) account(r *http.Request) *Account {
	c, err := r.Cookie("usid")
	if err != nil {
		return nil
	}
	return s.accounts[s.sessions[c.Value]]
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, err := r.Cookie("lang"); err != nil || c.Value != "en" {
		http.Error(w, "the language cookie is missing", http.StatusBadRequest)
		return
	}
	acct := s.account(r)
	path := strings.Trim(r.URL.Path, "/")
	switch {
	case path == "":
		page(w, acct, "<h2>Upload</h2>")
	case path == "account/login" && r.Method == http.MethodPost:
		s.login(w, r)
	case path == "captcha":
		w.Header().Set("Content-Type", "image/gif")
		fmt.Fprint(w, Picture)
	case path == "stat/download":
		s.stat(w, acct)
	case path == "main/acceptterms":
		s.terms(w, r)
	case path == "load/premium" && r.Method == http.MethodPost:
		s.loadPremium(w, r, acct)
	case strings.HasPrefix(path, "l/"):
		fmt.Fprint(w, "file body")
	default:
		s.file(w, r, path, acct)
	}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	a := s.accounts[r.FormValue("email")]
	switch {
	case s.loginCaptcha && r.FormValue("captcha") != LoginAnswer:
		page(w, nil, `<form action="/account/login/" method="post" id="loginForm"><input type="text" name="email">`+
			`<img src="/captcha/?366561" id="captcha_img"><input name="captcha" type="text"></form>`)
	case a == nil || a.Password != r.FormValue("password"):
		page(w, nil, `<span class="error">Wrong email or password.</span>`)
	default:
		s.nextID++
		sid := fmt.Sprintf("session%d", s.nextID)
		s.sessions[sid] = a.Email
		s.signIns++
		http.SetCookie(w, &http.Cookie{Name: "usid", Value: sid, Path: "/"})
		http.Redirect(w, r, "/", http.StatusFound)
	}
}

func (s *Server) stat(w http.ResponseWriter, a *Account) {
	if a == nil {
		page(w, nil, `<form action="/account/login/" method="post"></form>`)
		return
	}
	var plan string
	switch {
	case a.Eternal:
		plan = "You have eternal premium"
	case a.Premium:
		plan = "You have premium till " + a.Until.Format("1/2/06")
	default:
		plan = "You have a free account"
	}
	page(w, a, fmt.Sprintf(`<p>%s</p><p>Downloaded in last 24 hours: %.2f of %.0f GB</p>`, plan, a.UsedGB, a.DailyGB))
}

func (s *Server) terms(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Requested-With") != "XMLHttpRequest" || r.FormValue("ajax") != "1" || r.FormValue("s") == "" {
		page(w, nil, "<p>Terms Of Use</p>")
		return
	}
	s.termsAsked++
	fmt.Fprintf(w, `<p>Terms Of Use</p><form action="" method="post" id="acceptTerms"></form>
<script>
$('#acceptTerms').submit(function(e) {
	var h = $('#freeLoad input[name=h]').val();
	$('#freeLoad input[name=t]').val('%s');
	$('#freeLoad input[name=h]').val(h.substr(0,10)+'%s');
	$('#freeLoad input[name=free]').click();
});
</script>`, termsT, termsH)
}

func (s *Server) loadPremium(w http.ResponseWriter, r *http.Request, a *Account) {
	switch {
	case a == nil || !a.Premium && !a.Eternal:
		fmt.Fprint(w, `{"errors":["Premium required"]}`)
	case a.LimitReached:
		fmt.Fprint(w, `{"errors":["It is strange, but you have reached a download limit for today (20 GB)"]}`)
	default:
		fmt.Fprintf(w, `{"ok":"%s"}`, strings.ReplaceAll(s.Link(r.FormValue("hash")), "/", `\/`))
	}
}

func (s *Server) file(w http.ResponseWriter, r *http.Request, id string, a *Account) {
	f, ok := s.files[id]
	if !ok {
		page(w, a, `<span class="error">File not found</span>`)
		return
	}
	premium := a != nil && (a.Premium || a.Eternal)
	if r.Method == http.MethodGet && premium && a.Direct {
		http.Redirect(w, r, s.Link(id), http.StatusFound)
		return
	}
	if r.Method == http.MethodPost {
		switch r.FormValue("free") {
		case "Slow download":
			s.slow(w, r, id, f)
		case "Get download link":
			s.answer(w, r, id)
		default:
			http.Error(w, "unknown form", http.StatusBadRequest)
		}
		return
	}
	info := fmt.Sprintf(`<div class="comment">Download file</div>
<h2 style="margin:0">%s</h2>
<div class="comment">
	%s
	</div>`, html.EscapeString(f.Name), f.Size)
	if f.PremiumOnly {
		page(w, a, info+`<span class="error">This file is available only for Premium users</span>`)
		return
	}
	page(w, a, info+fmt.Sprintf(`<form action="" method="post" id="freeLoad">
	<input type="hidden" name="hash" value="%s">
	<input type="hidden" name="s" value="1797000100">
	<input type="hidden" name="t" value="0">
	<input type="hidden" name="h" value="%s">
	<input type="submit" class="submit" name="free" value="Slow download">
	</form>`, id, formH))
}

// slow answers the free download form with the countdown and its captcha.
func (s *Server) slow(w http.ResponseWriter, r *http.Request, id string, f File) {
	if r.FormValue("t") != termsT || r.FormValue("h") != formH+termsH || r.FormValue("hash") != id || r.FormValue("s") != "1797000100" {
		page(w, nil, `<span class="error">Wrong request</span>`)
		return
	}
	switch {
	case s.daily:
		page(w, nil, `<p>You have reached the limit for today</p>`)
		return
	case s.waits > 0:
		s.waits--
		page(w, nil, fmt.Sprintf(`<p>Please wait %d minutes before downloading next file</p>`, s.waitMinutes))
		return
	}
	page(w, nil, fmt.Sprintf(`<div>Download file <b>%s</b></div>
<div id="freeDiv"></div>
<script>
var sec = %d, sInt, s = 'Please wait %%s before downloading or... become Premium and download without waiting.';
function countDown() {
	var f = $('#freeDiv');
	if (sec < 0) {
		f.html('<div style="margin: 10px auto" class="center">\
		<form action="" method="post">\
		<input type="hidden" name="antispam" value="'+(window.antispam?antispam:'spam')+'">\
		<input type="hidden" name="hash" value="%s">\
		<input type="hidden" name="s" value="1797000100">\
		<input type="hidden" name="t" value="%s">\
		<input type="hidden" name="c" value="%s">\
		<input type="hidden" name="h" value="%s">\
		<div id="rcp4a"></div> \
		<input type="submit" class="submit" value="Get download link" name="free"> \
		</form></div>');
		hcaptcha.render('rcp4a', {
			'sitekey': '%s'
		});
		return;
	}
	sec--;
}
</script>`, html.EscapeString(f.Name), Countdown, id, termsT, stepC, stepH, SiteKey))
}

// answer hands out the link for the captcha's answer.
func (s *Server) answer(w http.ResponseWriter, r *http.Request, id string) {
	if r.FormValue("c") != stepC || r.FormValue("h") != stepH || r.FormValue("antispam") != "spam" || r.FormValue("kpw") != "spam" {
		page(w, nil, `<span class="error">Wrong request</span>`)
		return
	}
	if r.FormValue("h-captcha-response") != Token {
		page(w, nil, `<span class="error">Wrong captcha protection code</span>`)
		return
	}
	page(w, nil, fmt.Sprintf(`<div style="margin: 10px auto 20px" class="center">
	<a href="%s"><b>Download file</b></a></div>`, s.Link(id)))
}

// page writes body inside Upstore's frame, which links the sign-out for a
// signed-in visitor.
func page(w http.ResponseWriter, a *Account, body string) {
	menu := `<li><a href="/account/login/" class="login">Sign in</a></li>`
	if a != nil {
		menu = `<li><a href="/account/logout/">Sign out</a></li>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!DOCTYPE html><html><head><title>Upstore</title></head><body>
<ul class="userMenu">%s</ul>
<div id="content">%s</div></body></html>`, menu, body)
}
