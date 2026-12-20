// Package wstest is a stand-in for Webshare's API, answering in the XML the
// live API answers in.
package wstest

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// File is one file the server holds.
type File struct {
	Name string
	Body []byte
	// Locked is a file with a download password.
	Locked bool
}

// Account is the one login the server takes, whose password is Password.
type Account struct {
	User string
	// VIPDays is the VIP time left, Credits the credits for a login
	// without it.
	VIPDays, Credits int
}

const (
	// Salt is the salt the server names for its account, and Password the
	// password it takes.
	Salt     = "UYlmN3cJ"
	Password = "hunter2"
	// passwordHash is the SHA-1 of the MD5-crypt of Password under Salt,
	// "$1$UYlmN3cJ$aTug8n1f4xumzyp0u8ddO0" as openssl passwd -1 writes it.
	passwordHash = "97765e862c493ce0a73f97bbcc76099ce0a80954"
)

// Server is a fake Webshare. URL is its base, as the client takes it.
type Server struct {
	URL string
	srv *httptest.Server

	mu      sync.Mutex
	files   map[string]File
	account *Account
	tokens  map[string]bool
	logins  int
	calls   []string
}

func New(t *testing.T) *Server {
	s := &Server{files: map[string]File{}, tokens: map[string]bool{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL
	return s
}

func (s *Server) Client() *http.Client { return s.srv.Client() }

// Add stores a file under id and returns its link as the site writes it.
func (s *Server) Add(id string, f File) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[id] = f
	return "https://webshare.cz/#/file/" + id + "/" + strings.ReplaceAll(f.Name, " ", "-")
}

// SetAccount makes a the login the server takes.
func (s *Server) SetAccount(a Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.account = &a
}

// Forget ends every session.
func (s *Server) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens = map[string]bool{}
}

// Logins is how often the server was signed in to.
func (s *Server) Logins() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins
}

// Calls are the API methods asked, in order.
func (s *Server) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := strings.CutPrefix(r.URL.Path, "/dl/"); ok {
		mode, id, _ := strings.Cut(id, "/")
		f, ok := s.files[id]
		if !ok || mode == "vip" && !s.vip() {
			http.NotFound(w, r)
			return
		}
		w.Write(f.Body)
		return
	}
	method := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/"), "/")
	s.calls = append(s.calls, method)
	r.ParseForm()
	w.Header().Set("Content-Type", "text/xml; charset=UTF-8")
	switch method {
	case "file_info":
		f, ok := s.files[r.PostForm.Get("ident")]
		switch {
		case !ok:
			fatal(w, "FILE_INFO_FATAL_1", "File not found.")
		case f.Locked:
			fatal(w, "FILE_INFO_FATAL_2", "Incorrect password.")
		default:
			ok200(w, fmt.Sprintf("<name>%s</name><description></description><size>%d</size><type>bin</type><adult>0</adult><queued>0</queued>"+
				"<positive_votes>0</positive_votes><negative_votes>0</negative_votes><available>1</available><password>0</password>"+
				"<removed>0</removed><removed_at/><removal_reason/><copyrighted>0</copyrighted><yours>0</yours>", html.EscapeString(f.Name), len(f.Body)))
		}
	case "file_link":
		id := r.PostForm.Get("ident")
		f, ok := s.files[id]
		switch {
		case !ok:
			fatal(w, "FILE_LINK_FATAL_1", "File not found.")
		case f.Locked:
			fatal(w, "FILE_LINK_FATAL_3", "Incorrect password.")
		case s.tokens[r.PostForm.Get("wst")]:
			ok200(w, "<link>"+s.URL+"/dl/vip/"+id+"</link>")
		default:
			ok200(w, "<link>"+s.URL+"/dl/free/"+id+"</link>")
		}
	case "salt":
		if s.account == nil || r.PostForm.Get("username_or_email") != s.account.User {
			fatal(w, "SALT_FATAL_1", "User not found.")
			return
		}
		ok200(w, "<salt>"+Salt+"</salt>")
	case "login":
		a := s.account
		if a == nil || r.PostForm.Get("username_or_email") != a.User || r.PostForm.Get("password") != passwordHash ||
			r.PostForm.Get("digest") != digest(a.User, Password) {
			fatal(w, "LOGIN_FATAL_1", "Invalid credentials.")
			return
		}
		s.logins++
		token := fmt.Sprintf("tok%04dxyz", s.logins)
		s.tokens[token] = true
		ok200(w, "<token>"+token+"</token>")
	case "user_data":
		if !s.tokens[r.PostForm.Get("wst")] {
			fatal(w, "GET_USER_DATA_1", "Access denied.")
			return
		}
		ok200(w, fmt.Sprintf("<id>1</id><ident>a1b2c3</ident><username>%s</username><vip>%d</vip><vip_days>%d</vip_days><vip_hours>0</vip_hours>"+
			"<vip_minutes>0</vip_minutes><credits>%d</credits><points>0</points>", html.EscapeString(s.account.User),
			min(s.account.VIPDays, 1), s.account.VIPDays, s.account.Credits))
	default:
		http.NotFound(w, r)
	}
}

// vip reports whether the account may download at VIP speed. The caller
// holds s.mu.
func (s *Server) vip() bool {
	return s.account != nil && (s.account.VIPDays > 0 || s.account.Credits > 0)
}

func digest(user, password string) string {
	sum := md5.Sum([]byte(user + ":Webshare:" + password))
	return hex.EncodeToString(sum[:])
}

func ok200(w http.ResponseWriter, fields string) {
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>`+"\n<response><status>OK</status>%s<app_version>30</app_version></response>", fields)
}

func fatal(w http.ResponseWriter, code, message string) {
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>`+"\n<response><status>FATAL</status><code>%s</code><message>%s</message><app_version>30</app_version></response>", code, message)
}
