package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestOneCallersLinkChecksAreBounded(t *testing.T) {
	var l linkChecks
	leave := make([]func(), linkChecksAtOnce)
	for i := range leave {
		var err error
		if leave[i], err = l.enter(t.Context(), "browser"); err != nil {
			t.Fatal(err)
		}
	}
	short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := l.enter(short, "browser"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a check past the ones at once answered %v, want it to wait", err)
	}
	if done, err := l.enter(t.Context(), "phone"); err != nil {
		t.Errorf("another caller was held up: %v", err)
	} else {
		done()
	}
	leave[0]()
	refused := false
	for range linkChecksAMinute {
		done, err := l.enter(t.Context(), "browser")
		if refused = errors.Is(err, errLinkChecksFull); refused {
			break
		}
		done()
	}
	if !refused {
		t.Errorf("more than %d checks went through in a moment", linkChecksAMinute)
	}
}

func TestALinkCheckTooManyIsRefused(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	t.Cleanup(srv.Close)
	last := 0
	for range linkChecksAMinute + 5 {
		last, _ = get(t, srv.URL+"/api/ytdlp/link?url=nothing")
		if last == http.StatusTooManyRequests {
			return
		}
	}
	t.Errorf("the last of %d checks answered %d, want 429", linkChecksAMinute+5, last)
}
