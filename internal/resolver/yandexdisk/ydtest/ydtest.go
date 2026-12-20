// Package ydtest is a stand-in for Yandex's public Disk API, answering in the
// shapes the live API answers in.
package ydtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Server is a fake Disk API. URL is its base, as the client takes it.
type Server struct {
	URL string
	srv *httptest.Server

	mu sync.Mutex
	// shares maps a share's key to its files, by their path inside the
	// share. A share of one file holds it under "/".
	shares map[string]map[string][]byte
	names  map[string]string
	paths  []string
}

func New(t *testing.T) *Server {
	s := &Server{shares: map[string]map[string][]byte{}, names: map[string]string{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL
	return s
}

func (s *Server) Client() *http.Client { return s.srv.Client() }

// AddFile shares one file under key.
func (s *Server) AddFile(key, name string, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shares[key] = map[string][]byte{"/": body}
	s.names[key] = name
}

// AddFolder shares a folder called name under key, holding files by their
// path inside it, such as "/maps/north.png".
func (s *Server) AddFolder(key, name string, files map[string][]byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shares[key] = files
	s.names[key] = name
}

// Paths are the API calls the server answered, in order.
func (s *Server) Paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.paths...)
}

type item struct {
	Path     string `json:"path"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	Size     int64  `json:"size,omitempty"`
	Embedded *page  `json:"_embedded,omitempty"`
}

type page struct {
	Path   string `json:"path"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
	Total  int    `json:"total"`
	Items  []item `json:"items"`
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key, file, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/dl/"), "/"); ok && strings.HasPrefix(r.URL.Path, "/dl/") {
		body, found := s.shares[key]["/"+file]
		if file == "" {
			body, found = s.shares[key]["/"]
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
		return
	}
	s.paths = append(s.paths, r.URL.Path+"?"+r.URL.RawQuery)
	key := path.Base(r.URL.Query().Get("public_key"))
	files, ok := s.shares[key]
	at := path.Clean("/" + r.URL.Query().Get("path"))
	if !ok {
		notFound(w)
		return
	}
	switch r.URL.Path {
	case "/v1/disk/public/resources":
		it, ok := s.item(key, files, at, r)
		if !ok {
			notFound(w)
			return
		}
		json.NewEncoder(w).Encode(it)
	case "/v1/disk/public/resources/download":
		if _, found := files[at]; !found {
			if _, single := files["/"]; !single || at != "/" {
				notFound(w)
				return
			}
		}
		href := s.URL + "/dl/" + key + at
		json.NewEncoder(w).Encode(map[string]any{"method": "GET", "href": href, "templated": false})
	default:
		notFound(w)
	}
}

// item answers for the file or folder at in the share key, with one page of
// a folder's items as the limit and offset ask.
func (s *Server) item(key string, files map[string][]byte, at string, r *http.Request) (item, bool) {
	if body, single := files["/"]; single {
		return item{Path: "/", Type: "file", Name: s.names[key], Size: int64(len(body))}, at == "/"
	}
	if body, ok := files[at]; ok {
		return item{Path: at, Type: "file", Name: path.Base(at), Size: int64(len(body))}, true
	}
	children := map[string]item{}
	for p, body := range files {
		rel, ok := strings.CutPrefix(p, strings.TrimSuffix(at, "/")+"/")
		if !ok {
			continue
		}
		first, rest, deeper := strings.Cut(rel, "/")
		child := path.Join(at, first)
		if deeper && rest != "" {
			children[child] = item{Path: child, Type: "dir", Name: first}
		} else {
			children[child] = item{Path: child, Type: "file", Name: first, Size: int64(len(body))}
		}
	}
	if len(children) == 0 {
		return item{}, false
	}
	keys := make([]string, 0, len(children))
	for k := range children {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 20
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	pg := &page{Path: at, Limit: limit, Offset: offset, Total: len(keys), Items: []item{}}
	for _, k := range keys[min(offset, len(keys)):min(offset+limit, len(keys))] {
		pg.Items = append(pg.Items, children[k])
	}
	name := path.Base(at)
	if at == "/" {
		name = s.names[key]
	}
	return item{Path: at, Type: "dir", Name: name, Embedded: pg}, true
}

func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	w.Write([]byte(`{"error":"DiskNotFoundError","description":"Resource not found.","message":"Не удалось найти запрошенный ресурс."}`))
}
