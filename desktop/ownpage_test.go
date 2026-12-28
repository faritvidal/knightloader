package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOnlyTheProgramsOwnPageCallsTheRuntime(t *testing.T) {
	h := ownPageOnly(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for _, c := range []struct {
		path, origin, kind string
		want               int
	}{
		{"/wails/runtime", "http://wails.localhost", "application/json", http.StatusOK},
		{"/wails/runtime", "", "application/json", http.StatusOK},
		{"/wails/runtime", "null", "application/json", http.StatusForbidden},
		{"/wails/runtime", "", "text/plain;charset=UTF-8", http.StatusForbidden},
		{"/wails/runtime", "", "", http.StatusForbidden},
		{"/remote/x/y/api/tasks", "null", "text/plain", http.StatusOK},
	} {
		r := httptest.NewRequest(http.MethodPost, c.path, strings.NewReader("{}"))
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.kind != "" {
			r.Header.Set("Content-Type", c.kind)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s from %q as %q = %d, want %d", c.path, c.origin, c.kind, w.Code, c.want)
		}
	}
}
