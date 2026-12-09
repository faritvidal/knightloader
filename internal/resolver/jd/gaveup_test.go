package jd

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

// failedLinkJD holds the one link of task t1 in its download list, a tenth
// loaded and stopped in the status the test gives.
func failedLinkJD(status string, skipped bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/downloadsV2/queryPackages":
			_, _ = w.Write([]byte(`{"data":[{"uuid":9,"name":"KL-t1","status":""}]}`))
		case "/downloadsV2/queryLinks":
			skip := "false"
			if skipped {
				skip = "true"
			}
			_, _ = w.Write([]byte(`{"data":[{"uuid":1,"name":"a.bin","bytesTotal":100,"bytesLoaded":10,"status":"` + status + `","skipped":` + skip + `}]}`))
		default:
			_, _ = w.Write([]byte(`{"data":null}`))
		}
	})
}

func TestALinkJDGaveUpOnFailsAtOnceWithItsCause(t *testing.T) {
	for _, c := range []struct {
		status  string
		skipped bool
		want    core.Reason
	}{
		{"File not found", false, core.ReasonGone},
		{"Plugin defect", false, core.ReasonUnavailable},
		{"Skipped - Account required", true, core.ReasonAuth},
		{"CRC Error", false, core.ReasonUnknown},
	} {
		t.Run(c.status, func(t *testing.T) {
			srv := httptest.NewServer(failedLinkJD(c.status, c.skipped))
			defer srv.Close()
			got := make(chan core.Update, 8)
			b := NewBackend(srv.URL, func(_ string, u core.Update) { got <- u })

			b.Download("t1", "https://rapidgator.example/file/aaa", nil, 0)
			defer b.Remove("t1", false)

			deadline := time.After(5 * time.Second)
			for {
				select {
				case u := <-got:
					if u.Status != core.StatusError {
						continue
					}
					if u.Reason != c.want || !strings.Contains(u.Err, c.status) {
						t.Fatalf("update %+v, want JD's %q with reason %q", u, c.status, c.want)
					}
					return
				case <-deadline:
					t.Fatal("the link JD gave up on still reads as running")
				}
			}
		})
	}
}

func TestALinkStillOnItsWayIsNotTakenForOneJDGaveUpOn(t *testing.T) {
	for _, status := range []string{"", "Downloading", "Waiting for reconnect", "Connecting...", "Temporarily unavailable, retry in 5m"} {
		if _, over := gaveUp([]DownloadLink{{Status: status}}); over {
			t.Errorf("gaveUp(%q) = true, want the link left to JD", status)
		}
	}
}

func TestAHosterWaitThatNeverEndsStillRunsOut(t *testing.T) {
	now := time.Now()
	if stalled(now.Add(-4*time.Hour), now, now) {
		t.Error("a four-hour cool-down counts as a stall")
	}
	if stalled(now.Add(-4*time.Hour), now.Add(-time.Minute), now) {
		t.Error("the minute after a cool-down ended counts as a stall")
	}
	if !stalled(now.Add(-stallLimit-time.Minute), now.Add(-stallLimit-time.Minute), now) {
		t.Error("no progress past the stall limit does not count as a stall")
	}
	if !stalled(now.Add(-waitLimit-time.Minute), now, now) {
		t.Error("a hoster wait with no progress past the wait limit does not count as a stall")
	}
}
