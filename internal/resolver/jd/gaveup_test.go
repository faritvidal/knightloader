package jd

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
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
		{"File exists", false, core.ReasonUnknown},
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

// A file already in the folder is the collision the app asks about, so it is
// reported as that, with the name JD would have written.
func TestAFileAlreadyInTheFolderIsReportedAsInTheWay(t *testing.T) {
	for _, c := range []struct {
		status  string
		skipped bool
	}{
		{"File exists", false},
		{"Skipped - File already exists", true},
	} {
		t.Run(c.status, func(t *testing.T) {
			u, over := gaveUp([]DownloadLink{{Name: "SHA256SUMS", Status: c.status, Skipped: c.skipped}})
			if !over || u.Status != core.StatusError {
				t.Fatalf("gaveUp = %+v, %v; want the download failed", u, over)
			}
			if u.Code != core.CodeFileExists || u.Params["file"] != "SHA256SUMS" || u.Name != "SHA256SUMS" {
				t.Errorf("code %q, params %v, name %q; want %q about SHA256SUMS", u.Code, u.Params, u.Name, core.CodeFileExists)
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

// Under the policy to keep both files, a link stopped by a file of its name
// goes on under the next free name instead of failing.
func TestAFileInTheWayIsKeptBesideTheNewOneUnderTheNextFreeName(t *testing.T) {
	var mu sync.Mutex
	var renamed, reset string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/downloadsV2/queryPackages":
			_, _ = w.Write([]byte(`{"data":[{"uuid":9,"name":"KL-t1","status":""}]}`))
		case "/downloadsV2/queryLinks":
			if reset == "" {
				_, _ = w.Write([]byte(`{"data":[{"uuid":1,"name":"a.bin","bytesTotal":100,"status":"File exists"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"uuid":1,"name":"a (2).bin","bytesTotal":100,"bytesLoaded":100,"finished":true,"status":"Finished"}]}`))
		case "/downloadsV2/renameLink":
			renamed = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"data":null}`))
		case "/downloadsV2/resetLinks":
			reset = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"data":null}`))
		default:
			_, _ = w.Write([]byte(`{"data":null}`))
		}
	}))
	defer srv.Close()
	got := make(chan core.Update, 16)
	b := NewBackend(srv.URL, func(_ string, u core.Update) { got <- u })
	b.FreeName = func(taskID, name string) (string, bool) {
		if taskID != "t1" || name != "a.bin" {
			t.Errorf("FreeName(%q, %q), want t1 and a.bin", taskID, name)
		}
		return "a (2).bin", true
	}

	b.Download("t1", "https://rapidgator.example/file/aaa", nil, 0)
	defer b.Remove("t1", false)

	deadline := time.After(5 * time.Second)
	for {
		select {
		case u := <-got:
			if u.Status == core.StatusError {
				t.Fatalf("update %+v, want the download carried on beside the file", u)
			}
			if u.Status != core.StatusDone {
				continue
			}
			mu.Lock()
			defer mu.Unlock()
			if want := url.QueryEscape("1") + "&" + url.QueryEscape(`"a (2).bin"`); renamed != want {
				t.Errorf("renameLink got %q, want %q", renamed, want)
			}
			if !strings.Contains(reset, url.QueryEscape("[1]")) {
				t.Errorf("resetLinks got %q, want link 1 started again", reset)
			}
			return
		case <-deadline:
			t.Fatal("the download never finished under the free name")
		}
	}
}
