package jd

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

// slowStartJD holds the first question Download asks until the test lets it
// go, as a busy JD keeps the link from being added for a while, and counts the
// links it was given.
type slowStartJD struct {
	release chan struct{}
	once    sync.Once
	asked   chan struct{}

	mu   sync.Mutex
	adds int
}

func newSlowStartJD() *slowStartJD {
	return &slowStartJD{release: make(chan struct{}), asked: make(chan struct{})}
}

func (f *slowStartJD) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/linkgrabberv2/queryPackages" {
			held := false
			f.once.Do(func() { held = true })
			if held {
				close(f.asked)
				<-f.release
			}
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/linkgrabberv2/addLinks":
			f.adds++
			_, _ = w.Write([]byte(`{"data":{"id":1}}`))
		case "/linkgrabberv2/queryPackages", "/downloadsV2/queryPackages":
			_, _ = w.Write([]byte(`{"data":[]}`))
		default:
			_, _ = w.Write([]byte(`{"data":null}`))
		}
	})
}

func (f *slowStartJD) added() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.adds
}

func TestATaskStoppedBeforeJDHasItsLinkNeverReachesJD(t *testing.T) {
	for _, stop := range []string{"remove", "pause"} {
		t.Run(stop, func(t *testing.T) {
			f := newSlowStartJD()
			srv := httptest.NewServer(f.handler())
			defer srv.Close()
			b := NewBackend(srv.URL, func(string, core.Update) {})

			b.Download("t1", "https://rapidgator.example/file/aaa", nil, 0)
			<-f.asked
			if stop == "remove" {
				b.Remove("t1", false)
			} else {
				b.Pause("t1")
			}
			close(f.release)
			time.Sleep(300 * time.Millisecond)
			if n := f.added(); n != 0 {
				t.Fatalf("JD was given the link %d times after the %s", n, stop)
			}

			if stop == "pause" {
				b.Resume("t1")
				defer b.Remove("t1", false)
				deadline := time.Now().Add(3 * time.Second)
				for time.Now().Before(deadline) && f.added() == 0 {
					time.Sleep(10 * time.Millisecond)
				}
				if n := f.added(); n != 1 {
					t.Errorf("JD was given the link %d times after the resume, want once", n)
				}
			}
		})
	}
}
