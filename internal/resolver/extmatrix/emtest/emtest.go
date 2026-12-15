// Package emtest is a stand-in for ExtMatrix: the link checker, the free
// download's ticket and link as the site's script asks for them, the API's
// premium download and the download server. Refusals carry the codes the
// site's script knows.
package emtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Token is the one answer to the Turnstile check the site takes, and Key the
// API key of a premium account.
const (
	Token = "turnstile-answer"
	Key   = "premium-key"
)

// File is one file the server holds.
type File struct {
	Name        string
	Body        []byte
	PremiumOnly bool
	Unavailable bool
}

// Server is a fake ExtMatrix, site and API in one. URL is what the client
// takes for both.
type Server struct {
	URL string
	srv *httptest.Server

	// Wait is the countdown of a free download in seconds.
	Wait int
	// Limited has every free download refused as over the address's limit.
	Limited bool
	// ExpireTickets is how many tickets in a row the link call turns down as
	// expired.
	ExpireTickets int

	mu      sync.Mutex
	files   map[string]File
	issued  int
	tickets map[string]string
	answers []string
}

func New(t *testing.T) *Server {
	s := &Server{files: map[string]File{}, tickets: map[string]string{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL
	return s
}

func (s *Server) Client() *http.Client { return s.srv.Client() }

// Add stores f under id and returns its link as people paste it.
func (s *Server) Add(id string, f File) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[id] = f
	return "https://www.extmatrix.com/files/" + id + "/" + strings.ReplaceAll(f.Name, " ", "_") + ".html"
}

// Answers lists every captcha answer the link call got, oldest first.
func (s *Server) Answers() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.answers...)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.URL.Path == "/v2/api/files/check-links" && r.Method == http.MethodPost:
		s.check(w, r)
	case len(parts) == 4 && strings.Join(parts[:3], "/") == "v2/api/download" && r.Method == http.MethodGet:
		s.ticket(w, parts[3])
	case len(parts) == 5 && strings.Join(parts[:3], "/") == "v2/api/download" && parts[4] == "link" && r.Method == http.MethodPost:
		s.link(w, r, parts[3])
	case r.URL.Path == "/download":
		s.premium(w, r)
	case len(parts) == 2 && parts[0] == "get":
		s.download(w, r, parts[1])
	default:
		http.NotFound(w, r)
	}
}

func refuse(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code, "message": "refused"}})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URLs string `json:"urls"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		refuse(w, http.StatusBadRequest, "invalid_input")
		return
	}
	var items []map[string]any
	for _, u := range strings.Split(in.URLs, "\n") {
		id := strings.TrimSuffix(strings.TrimPrefix(u, "https://www.extmatrix.com/files/"), ".html")
		if id == u {
			items = append(items, map[string]any{"url": u, "status": "unrecognized", "fileId": nil})
			continue
		}
		f, ok := s.files[id]
		if !ok {
			items = append(items, map[string]any{"url": u, "status": "dead", "fileId": id})
			continue
		}
		items = append(items, map[string]any{"url": u, "status": "valid", "fileId": id, "name": f.Name, "size": len(f.Body)})
	}
	reply(w, map[string]any{"items": items})
}

func (s *Server) ticket(w http.ResponseWriter, id string) {
	f, ok := s.files[id]
	if !ok {
		refuse(w, http.StatusNotFound, "file_not_found")
		return
	}
	s.issued++
	t := fmt.Sprintf("ticket-%d", s.issued)
	s.tickets[t] = id
	http.SetCookie(w, &http.Cookie{Name: "emsession", Value: "s-" + id, Path: "/"})
	reply(w, map[string]any{
		"file": map[string]any{"fileId": id, "name": f.Name, "size": len(f.Body), "premiumOnly": f.PremiumOnly,
			"premiumOnlyReason": "", "unavailable": f.Unavailable, "playable": false},
		"free":   map[string]any{"ticket": t, "waitSeconds": s.Wait, "retryAfter": 0, "limitReached": s.Limited},
		"viewer": map[string]any{"premium": false, "mode": "landing", "goToken": nil, "blocked": false},
	})
}

func (s *Server) link(w http.ResponseWriter, r *http.Request, id string) {
	var in struct {
		Ticket       string `json:"ticket"`
		CaptchaToken string `json:"captchaToken"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.answers = append(s.answers, in.CaptchaToken)
	switch {
	case s.tickets[in.Ticket] != id:
		refuse(w, http.StatusBadRequest, "ticket_invalid")
	case s.ExpireTickets > 0:
		s.ExpireTickets--
		refuse(w, http.StatusBadRequest, "ticket_expired")
	case in.CaptchaToken != Token:
		refuse(w, http.StatusBadRequest, "captcha_invalid")
	default:
		delete(s.tickets, in.Ticket)
		reply(w, map[string]any{"url": s.URL + "/get/" + id, "method": "GET"})
	}
}

func (s *Server) premium(w http.ResponseWriter, r *http.Request) {
	id := r.FormValue("file_id")
	if _, ok := s.files[id]; !ok || r.FormValue("api_key") != Key {
		return
	}
	fmt.Fprint(w, s.URL+"/get/"+id+"?premium=1")
}

func (s *Server) download(w http.ResponseWriter, r *http.Request, id string) {
	f, ok := s.files[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+f.Name+`"`)
	http.ServeContent(w, r, f.Name, time.Time{}, bytes.NewReader(f.Body))
}
