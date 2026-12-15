// Package gptest is a stand-in for GigaPeta: the home page with its sign-in
// form, the file pages with their download form and image captcha, and the
// download server. The markup keeps the parts the client reads in the shape
// JDownloader's plugin expects of the live site.
package gptest

import (
	"bytes"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Account is one login the server knows.
type Account struct {
	Login    string
	Password string
	// Premium is a plan that runs until Until.
	Premium bool
	Until   time.Time
}

// File is one file the server holds.
type File struct {
	Name string
	// Size is the size as the file page writes it, such as "1.5 MB".
	Size string
	Body []byte
	// AccountOnly is a file GigaPeta hands out to signed-in users only.
	AccountOnly bool
}

// Answer is the one answer the captcha takes.
const Answer = "482915"

// Picture is the captcha every key draws.
var Picture = []byte("GIF89a captcha")

const formToken = "form-token"

// Server answers for the accounts and files it was given. A client pointed
// at URL reaches it.
type Server struct {
	*httptest.Server

	mu       sync.Mutex
	accounts map[string]*Account
	files    map[string]File
	sessions map[string]string
	keys     map[string]bool
	waits    []string
	threads  bool
	form     bool
	captchas int
	requests []string
}

// New starts a server that closes when the test ends.
func New(t *testing.T) *Server {
	s := &Server{accounts: map[string]*Account{}, files: map[string]File{}, sessions: map[string]string{}, keys: map[string]bool{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// AddAccount lets a.Login in with a.Password.
func (s *Server) AddAccount(a Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[a.Login] = &a
}

// Add puts f under id and returns its link as people paste it.
func (s *Server) Add(id string, f File) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[id] = f
	return "https://gigapeta.com/dl/" + id
}

// WaitNext makes the next free download answer that the address may
// download again after wait, written as the site writes it, such as
// "1 hr. 2 min. 3 sec.".
func (s *Server) WaitNext(wait string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waits = append(s.waits, wait)
}

// Threads makes every file page say that the address is downloading
// already.
func (s *Server) Threads() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.threads = true
}

// PremiumForm makes a premium user's file page show a download form rather
// than redirect to the file.
func (s *Server) PremiumForm() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.form = true
}

// Captchas is how many captcha pictures were drawn.
func (s *Server) Captchas() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.captchas
}

// Requests is every request as "METHOD path", oldest first.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.requests...)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r.Method+" "+r.URL.Path)
	user := s.user(r)
	path := r.URL.Path
	switch {
	case path == "/" && r.Method == http.MethodPost:
		s.signIn(w, r)
	case path == "/":
		s.home(w, user)
	case path == "/img/captcha.gif":
		s.keys[r.URL.Query().Get("x")] = true
		s.captchas++
		w.Header().Set("Content-Type", "image/gif")
		w.Write(Picture)
	case strings.HasPrefix(path, "/dl/") && r.Method == http.MethodPost:
		s.free(w, r, strings.TrimPrefix(path, "/dl/"))
	case strings.HasPrefix(path, "/dl/"):
		s.file(w, r, strings.TrimPrefix(path, "/dl/"), user)
	case strings.HasPrefix(path, "/getfile/") && r.Method == http.MethodPost:
		id := strings.TrimPrefix(path, "/getfile/")
		if f, ok := s.files[id]; ok && user != nil && user.Premium {
			http.Redirect(w, r, s.URL+"/files/"+id+"/"+f.Name, http.StatusFound)
			return
		}
		http.NotFound(w, r)
	case strings.HasPrefix(path, "/files/"):
		id, _, _ := strings.Cut(strings.TrimPrefix(path, "/files/"), "/")
		f, ok := s.files[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, f.Name, time.Time{}, bytes.NewReader(f.Body))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) user(r *http.Request) *Account {
	ck, err := r.Cookie("sid")
	if err != nil {
		return nil
	}
	login, ok := s.sessions[ck.Value]
	if !ok {
		return nil
	}
	return s.accounts[login]
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	a := s.accounts[r.PostForm.Get("auth_login")]
	if r.PostForm.Get("auth_token") != formToken || a == nil || a.Password != r.PostForm.Get("auth_passwd") {
		s.home(w, nil)
		return
	}
	sid := "s" + strconv.Itoa(len(s.sessions)+1)
	s.sessions[sid] = a.Login
	http.SetCookie(w, &http.Cookie{Name: "sid", Value: sid, Path: "/"})
	http.Redirect(w, r, "/", http.StatusFound)
}

// Forget ends every session, as GigaPeta does after a while.
func (s *Server) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = map[string]string{}
}

func (s *Server) home(w http.ResponseWriter, user *Account) {
	fmt.Fprint(w, page(user, `<div id="upload-form-div">Upload files</div>`))
}

// page wraps content in the frame every page has: the sign-in form for a
// visitor, the account line for a signed-in user.
func page(user *Account, content string) string {
	var head string
	switch {
	case user == nil:
		head = `<form id="authdata" method="post" action="/">
<input class="text" type="text" name="auth_login" placeholder="login" />
<input class="text" type="password" name="auth_passwd" placeholder="password" />
<input type="hidden" name="auth_token" value="` + formToken + `" />
<input type="submit" value="enter &raquo;" />
</form>`
	case user.Premium:
		head = `<div id="authinfo"><p>You have <b>premium</b> account till ` + user.Until.Format("02.01.2006 15:04") + `</p><a href="/?exit">exit</a></div>`
	default:
		head = `<div id="authinfo"><p>You have <b>basic</b> account</p><a href="/?exit">exit</a></div>`
	}
	return `<html><head><title>GigaPeta.com</title></head><body>` + head + `<div id="content">` + content + `</div></body></html>`
}

func (s *Server) file(w http.ResponseWriter, r *http.Request, id string, user *Account) {
	f, ok := s.files[id]
	if !ok {
		fmt.Fprint(w, page(user, `<h1 class="big_error">404</h1>`))
		return
	}
	if user != nil && user.Premium {
		if !s.form {
			http.Redirect(w, r, s.URL+"/files/"+id+"/"+f.Name, http.StatusFound)
			return
		}
		fmt.Fprint(w, page(user, info(f)+`<form method="post" action="/getfile/`+id+`"><input type="submit" name="download" value="Download" /></form>`))
		return
	}
	fmt.Fprint(w, page(user, s.filePage(id, f, "")))
}

func info(f File) string {
	return `<table id="download"><tr><th class="name"><img src="/img/icons/file.png" alt="file" />-->` + html.EscapeString(f.Name) + `</td></tr>
<tr><th>Size</th><td>` + f.Size + `</td></tr></table>`
}

func (s *Server) filePage(id string, f File, note string) string {
	body := info(f) + note
	switch {
	case f.AccountOnly:
		body += `<div id="page_error"><p>To download this file please <a href=/reg>register</a>. It is fast, free, and assumes no obligations.</p></div>`
	case s.threads:
		body += `<div id="page_error">All threads for IP 192.0.2.7 are busy</div>`
	default:
		body += `<form method="post" action="/dl/` + id + `"><input type="hidden" name="s" value="t1" />
<img src="/img/captcha.gif" /><input type="text" name="captcha" /><input type="submit" name="download" value="Download" /></form>`
	}
	return body
}

func (s *Server) free(w http.ResponseWriter, r *http.Request, id string) {
	r.ParseForm()
	f, ok := s.files[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	q := r.PostForm
	if q.Get("captcha") != Answer || !s.keys[q.Get("captcha_key")] || q.Get("s") != "t1" || q.Get("download") != "Download" {
		fmt.Fprint(w, page(nil, s.filePage(id, f, "")))
		return
	}
	delete(s.keys, q.Get("captcha_key"))
	if len(s.waits) > 0 {
		wait := s.waits[0]
		s.waits = s.waits[1:]
		fmt.Fprint(w, page(nil, s.filePage(id, f, `<p><b>You will get ability to download next file after `+wait+` </b></p>`)))
		return
	}
	http.Redirect(w, r, s.URL+"/files/"+id+"/"+f.Name, http.StatusFound)
}
