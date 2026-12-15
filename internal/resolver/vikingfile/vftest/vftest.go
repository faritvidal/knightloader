// Package vftest is a stand-in for VikingFile: the check-file API, the file
// pages behind the redirect to a mirror domain with their Turnstile widget,
// the page's JSON answer to a solved check and the download server. The pages
// and answers are shaped as the live site's are.
package vftest

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"
)

//go:embed pages
var pageFiles embed.FS

// SiteKey is the key of the file page's Turnstile widget, and Token the one
// answer the page takes.
const (
	SiteKey = "0x4AAAAAAAgbsMNBuk2d3Qp6"
	Token   = "turnstile-answer"
)

// MirrorPath is where the fake sends a file link, standing in for the
// mirror domain the live site redirects its file pages to.
const MirrorPath = "/mirror/f/"

// File is one file the server holds.
type File struct {
	Name string
	Body []byte
	// Refuse has the page answer with this error instead of the link.
	Refuse string
	// NoCaptcha serves the page without a Turnstile widget.
	NoCaptcha bool
}

// Server is a fake VikingFile. URL is the site the client takes.
type Server struct {
	URL string
	// GoneStatus is the status of the page of a file that is not there, 404
	// as the mirror answers unless set.
	GoneStatus int

	srv   *httptest.Server
	pages *template.Template

	mu     sync.Mutex
	files  map[string]File
	posts  []Post
	checks [][]string
}

// Post is one answer to a file page as it came in.
type Post struct {
	ID      string
	Answer  string
	Referer string
}

func New(t *testing.T) *Server {
	s := &Server{files: map[string]File{}, pages: template.Must(template.ParseFS(pageFiles, "pages/*.html"))}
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
	return "https://vikingfile.com/f/" + id
}

// Posts lists every answer to a file page, oldest first.
func (s *Server) Posts() []Post {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Post(nil), s.posts...)
}

// Checks lists the hashes of every call to check-file, oldest first.
func (s *Server) Checks() [][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]string(nil), s.checks...)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch p := r.URL.Path; {
	case p == "/api/check-file" && r.Method == http.MethodPost:
		s.check(w, r)
	case strings.HasPrefix(p, "/f/"):
		http.Redirect(w, r, MirrorPath+strings.TrimPrefix(p, "/f/"), http.StatusFound)
	case strings.HasPrefix(p, MirrorPath) && r.Method == http.MethodPost:
		s.answer(w, r, strings.TrimPrefix(p, MirrorPath))
	case strings.HasPrefix(p, MirrorPath):
		s.page(w, strings.TrimPrefix(p, MirrorPath))
	case strings.HasPrefix(p, "/download/"):
		s.download(w, r, strings.TrimPrefix(p, "/download/"))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	ids := r.PostForm["hash[]"]
	s.checks = append(s.checks, ids)
	out := []map[string]any{}
	for _, id := range ids {
		f, ok := s.files[id]
		if !ok {
			out = append(out, map[string]any{"exist": false, "hash": id})
			continue
		}
		out = append(out, map[string]any{"exist": true, "hash": id, "name": f.Name, "size": len(f.Body)})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// size writes a size as the site does, in binary units with two decimals.
func size(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.2f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.2f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func (s *Server) page(w http.ResponseWriter, id string) {
	f, ok := s.files[id]
	name, status := "file.html", http.StatusOK
	if !ok {
		name, status = "gone.html", http.StatusNotFound
		if s.GoneStatus != 0 {
			status = s.GoneStatus
		}
	}
	key := SiteKey
	if f.NoCaptcha {
		key = ""
	}
	var b bytes.Buffer
	data := map[string]any{"Name": html.EscapeString(f.Name), "Size": size(len(f.Body)), "SiteKey": key}
	if err := s.pages.ExecuteTemplate(&b, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=UTF-8")
	http.SetCookie(w, &http.Cookie{Name: "PHPSESSID", Value: "s-" + id, Path: "/"})
	w.WriteHeader(status)
	_, _ = w.Write(b.Bytes())
}

// answer takes the Turnstile answer as the page's script posts it and
// answers with the link, or with the error and a client error status.
func (s *Server) answer(w http.ResponseWriter, r *http.Request, id string) {
	_ = r.ParseForm()
	got := r.PostForm.Get("cf-turnstile-response")
	s.posts = append(s.posts, Post{ID: id, Answer: got, Referer: r.Referer()})
	w.Header().Set("Content-Type", "application/json")
	f, ok := s.files[id]
	refuse := func(msg string) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
	}
	switch {
	case !ok:
		refuse("file not found")
	case !f.NoCaptcha && got != Token:
		refuse("bad captcha")
	case f.Refuse != "":
		refuse(f.Refuse)
	default:
		_ = json.NewEncoder(w).Encode(map[string]string{"link": s.URL + "/download/" + id + "/" + url.PathEscape(f.Name)})
	}
}

func (s *Server) download(w http.ResponseWriter, r *http.Request, rest string) {
	id, _, _ := strings.Cut(rest, "/")
	f, ok := s.files[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, f.Name, time.Time{}, bytes.NewReader(f.Body))
}
