package debrid

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// AllDebrid answers some links with a delayed id while it fetches the file
// first, and streaming hosts with a list of streams, neither with a link.
func TestAllDebridWaitsForADelayedLinkAndPicksAStream(t *testing.T) {
	orig := adDelayedEvery
	adDelayedEvery = 10 * time.Millisecond
	t.Cleanup(func() { adDelayedEvery = orig })

	var mu sync.Mutex
	polls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/v4/link/unlock", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("link") {
		case "https://rapidgator.net/file/x":
			_, _ = w.Write([]byte(`{"status":"success","data":{"id":"u1","filename":"movie.mkv","filesize":4096,"delayed":77}}`))
		default:
			_, _ = w.Write([]byte(`{"status":"success","data":{"id":"u2","filename":"clip","streams":[` +
				`{"id":"18-0","quality":360,"ext":"mp4","filesize":100},{"id":"22-0","quality":720,"ext":"mp4","filesize":900}]}}`))
		}
	})
	mux.HandleFunc("/v4/link/delayed", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("id"); got != "77" {
			t.Errorf("delayed id = %q, want 77", got)
		}
		mu.Lock()
		polls++
		n := polls
		mu.Unlock()
		if n < 3 {
			_, _ = w.Write([]byte(`{"status":"success","data":{"status":1,"time_left":20}}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"success","data":{"status":2,"time_left":0,"link":"https://cdn.alldebrid.com/dl/movie.mkv"}}`))
	})
	mux.HandleFunc("/v4/link/streaming", func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query(); q.Get("id") != "u2" || q.Get("stream") != "22-0" {
			t.Errorf("streaming params = %v, want the unlock's id and its largest stream", q)
		}
		_, _ = w.Write([]byte(`{"status":"success","data":{"link":"https://cdn.alldebrid.com/dl/clip.mp4","filename":"clip.mp4","filesize":900}}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ad := NewAllDebrid("AD-KEY")
	ad.base = srv.URL + "/v4"

	d, err := ad.Unlock(context.Background(), "https://rapidgator.net/file/x")
	if err != nil {
		t.Fatal(err)
	}
	if d.URL != "https://cdn.alldebrid.com/dl/movie.mkv" || d.Name != "movie.mkv" || d.Size != 4096 {
		t.Errorf("delayed unlock = %+v, want the link AllDebrid generated", d)
	}

	d, err = ad.Unlock(context.Background(), "https://streams.example/watch/1")
	if err != nil {
		t.Fatal(err)
	}
	if d.URL != "https://cdn.alldebrid.com/dl/clip.mp4" || d.Name != "clip.mp4" {
		t.Errorf("stream unlock = %+v, want the largest stream's link", d)
	}
}
