// Package turbobittest is a stand-in for the API of Turbobit and Hitfile: the
// calls the sites' web app makes for the link checker, a sign-in, a premium
// download and a free one. The answers keep the shapes the web app's scripts
// read, and the refusals the ones the API gave for files it does not know.
package turbobittest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Account is one account the server knows.
type Account struct {
	Email    string
	Password string
	// Status is the premium's state: active, banned or inactive.
	Status    string
	ExpiredAt string
	// BanType and BanEnd say why and until when a banned premium waits.
	BanType, BanEnd string
	// The traffic left and the limits, in gigabytes.
	DayLeft, DayLimit, MonthLeft, MonthLimit float64
	// NeedCaptcha makes the sign-in take a captcha.
	NeedCaptcha bool
}

// File is one file the server holds.
type File struct {
	Name        string
	Size        int64
	PremiumOnly bool
}

// Token is the one captcha answer the server takes.
const Token = "captcha-answer"

// SiteKey is the key of the captcha the server asks for.
const SiteKey = "0x4AAAAAAAexample"

// Server answers for the accounts and files it was given. A Host whose API is
// API reaches it.
type Server struct {
	*httptest.Server
	// API is where a client asks.
	API string

	mu       sync.Mutex
	accounts map[string]*Account
	files    map[string]File
	sessions map[string]string
	visits   map[string]bool
	waited   map[string]bool
	driver   string
	delay    int
	bans     []int
	premCap  bool
	logins   int
	requests []string
}

// New starts a server that closes when the test ends.
func New(t *testing.T) *Server {
	s := &Server{accounts: map[string]*Account{}, files: map[string]File{}, sessions: map[string]string{},
		visits: map[string]bool{}, waited: map[string]bool{}, driver: "turnstile", delay: 60}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	s.API = s.URL + "/api"
	t.Cleanup(s.Close)
	return s
}

// AddAccount lets a.Email in with a.Password.
func (s *Server) AddAccount(a Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[a.Email] = &a
}

// Add puts a file under id.
func (s *Server) Add(id string, f File) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[id] = f
}

// Driver sets the captcha the site asks for.
func (s *Server) Driver(d string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.driver = d
}

// Countdown sets the seconds the free download counts down after the captcha.
func (s *Server) Countdown(secs int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.delay = secs
}

// Ban makes the next free downloads wait, one for each of secs.
func (s *Server) Ban(secs ...int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bans = append(s.bans, secs...)
}

// PremiumCaptcha makes premium downloads ask for a captcha.
func (s *Server) PremiumCaptcha() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.premCap = true
}

// EndSessions forgets every session, as the site does after a while.
func (s *Server) EndSessions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = map[string]string{}
}

// Logins is how many sign-ins went through.
func (s *Server) Logins() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins
}

// Requests lists the calls made so far, as method and path.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.requests...)
}

// FileURL is where the server says a file downloads from.
func (s *Server) FileURL(id string, premium bool) string {
	kind := "free"
	if premium {
		kind = "premium"
	}
	return fmt.Sprintf("%s/dl/%s/%s", s.URL, kind, id)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r.Method+" "+r.URL.Path)
	in := map[string]any{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	fileID, _ := in["fileId"].(string)
	user := ""
	if c, err := r.Cookie("fd_session"); err == nil {
		user = s.sessions[c.Value]
	}
	if user != "" {
		w.Header().Set("X-Logged-In", "1")
	}
	visitor := ""
	if c, err := r.Cookie("compid"); err == nil {
		visitor = c.Value
	} else {
		visitor = fmt.Sprintf("v%d", len(s.requests))
		http.SetCookie(w, &http.Cookie{Name: "compid", Value: visitor, Path: "/"})
	}
	key := visitor + "/" + fileID

	switch r.Method + " " + r.URL.Path {
	case "POST /api/links/check":
		_ = r.ParseForm()
		var out []map[string]any
		for _, link := range strings.Split(r.PostForm.Get("links"), "\n") {
			id := link[strings.LastIndex(link, "/")+1:]
			id = strings.TrimSuffix(id, ".html")
			f, ok := s.files[id]
			row := map[string]any{"id": id, "url": link, "name": nil, "status": "inactive"}
			if ok {
				row["name"], row["status"] = f.Name, "active"
			}
			out = append(out, row)
		}
		writeJSON(w, http.StatusOK, out)
	case "GET /api/captcha":
		writeJSON(w, http.StatusOK, map[string]any{"driver": s.driver, "index": 2, "publicKey": SiteKey, "appType": "fd1"})
	case "POST /api/auth/login":
		a := s.accounts[fmt.Sprint(in["email"])]
		switch {
		case a != nil && a.NeedCaptcha && in["captchaResponse"] != Token:
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error_name": "invalid_captcha", "data": []any{}})
		case a == nil || a.Password != in["password"]:
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error_name": "password_incorrect", "data": map[string]any{"needCaptcha": false}})
		default:
			s.logins++
			sid := fmt.Sprintf("session-%d", s.logins)
			s.sessions[sid] = a.Email
			http.SetCookie(w, &http.Cookie{Name: "fd_session", Value: sid, Path: "/"})
			writeJSON(w, http.StatusOK, map[string]any{"success": true})
		}
	case "GET /api/premium/info":
		a := s.accounts[user]
		if a == nil {
			http.Redirect(w, r, s.URL+"?login=true", http.StatusFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": a.Status, "expiredAt": a.ExpiredAt,
			"banInfo":        map[string]any{"banType": nilIfEmpty(a.BanType), "end": a.BanEnd},
			"dayTrafficLeft": a.DayLeft, "dayTrafficLimit": a.DayLimit, "monthTrafficLeft": a.MonthLeft, "monthTrafficLimit": a.MonthLimit})
	case "POST /api/download/info":
		f, ok := s.files[fileID]
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error_name": "file_is_not_available_for_download", "data": []any{}})
			return
		}
		s.visits[key] = true
		out := map[string]any{"file": map[string]any{"id": fileID, "name": f.Name, "size": f.Size}, "premium": false,
			"premiumOnlyDownload": f.PremiumOnly}
		if a := s.accounts[user]; a != nil && a.Status == "active" {
			out["premium"], out["needCaptcha"] = true, s.premCap
			if !s.premCap {
				out["downloadUrls"] = []string{s.FileURL(fileID, true)}
			}
		}
		writeJSON(w, http.StatusOK, out)
	case "POST /api/download/premium/dhc":
		if in["captchaResponse"] != Token {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error_name": "invalid_captcha", "data": []any{}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"downloadUrls": []string{s.FileURL(fileID, true)}})
	case "POST /api/download/free/init":
		if _, ok := s.files[fileID]; !ok {
			http.NotFound(w, r)
			return
		}
		out := map[string]any{"directHit": !s.visits[key]}
		if len(s.bans) > 0 {
			out["ipBan"] = map[string]any{"type": "file_count", "delay": s.bans[0], "downloadCount": 1, "baseDelay": 60}
			s.bans = s.bans[1:]
		}
		writeJSON(w, http.StatusOK, out)
	case "POST /api/download/free/captcha":
		if in["captchaResponse"] != Token || in["captchaIndex"] != float64(2) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": map[string]any{"captcha": []string{"Incorrect captcha"}}})
			return
		}
		s.waited[key] = true
		writeJSON(w, http.StatusOK, map[string]any{"delay": s.delay})
	case "POST /api/download/free/prepare":
		writeJSON(w, http.StatusOK, map[string]any{"success": s.waited[key]})
	case "POST /api/download/free/start":
		if !s.waited[key] {
			writeJSON(w, http.StatusConflict, map[string]any{"message": "Download url expired"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"downloadUrl": s.FileURL(fileID, false)})
	default:
		http.NotFound(w, r)
	}
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
