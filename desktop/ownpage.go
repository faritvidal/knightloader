package main

import (
	"mime"
	"net/http"
	"strings"
)

// ownPageOnly keeps the runtime's calls to this program's own page. The window
// also frames the interface of another instance, whose sandbox gives it the
// origin null, and that page could otherwise call what main.go binds. A
// request a page sends without asking first can leave the origin out, but it
// cannot be declared as JSON.
func ownPageOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/wails/") {
			kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if r.Header.Get("Origin") == "null" || r.URL.Path == "/wails/runtime" && kind != "application/json" {
				http.Error(w, "only KnightLoader's own page may call this", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
