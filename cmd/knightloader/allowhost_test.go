package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllowHostAsksTheRunningServer(t *testing.T) {
	status := http.StatusOK
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(body))
		w.WriteHeader(status)
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().String()

	var out strings.Builder
	if err := allowHost(addr, "/kl", []string{"https://Files.Example.com/"}, &out); err != nil {
		t.Fatal(err)
	}
	if want := `POST /kl/api/hosts {"host":"files.example.com"}`; len(got) != 1 || got[0] != want {
		t.Errorf("the server got %q, want %q", got, want)
	}
	if err := allowHost(addr, "", []string{"tower.local"}, &out); err != nil || len(got) != 1 {
		t.Errorf("a home name = %v and reached the server with %q", err, got)
	}
	status = http.StatusUnauthorized
	if err := allowHost(addr, "", []string{"files.example.com"}, &out); err != nil {
		t.Errorf("with a password = %v", err)
	}
	status = http.StatusInternalServerError
	for _, args := range [][]string{nil, {"a.example", "b.example"}, {"*.example.com"}, {"files.example.com"}} {
		if err := allowHost(addr, "", args, &out); err == nil {
			t.Errorf("allow-host %q succeeded", args)
		}
	}
}
