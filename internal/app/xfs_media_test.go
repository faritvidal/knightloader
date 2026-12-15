package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/confirm"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

func TestAVideoSitesPlayerFileIsSavedUnderTheVideosNameWithThePlayerAsReferer(t *testing.T) {
	if raceEnabled {
		t.Skip("gopeed v1.9.3 races on a task's status when a real transfer starts")
	}
	body := bytes.Repeat([]byte("isle of dogs "), 4096)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/abcdefghijkl":
			_, _ = w.Write([]byte(`<title>Isle of Dogs - Example Video</title><video src="` + srv.URL + `/v/abcdefghijkl/video.mp4"></video>`))
		case "/v/abcdefghijkl/video.mp4":
			if r.Header.Get("Referer") != srv.URL+"/abcdefghijkl" {
				http.Error(w, "hotlinking", http.StatusForbidden)
				return
			}
			http.ServeContent(w, r, "video.mp4", time.Time{}, bytes.NewReader(body))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	site := &xfs.Site{ID: "examplevideo", Name: "Example Video", Host: "examplevideo.net", Media: xfs.Video, FreeConns: 1}
	a := newCrawlApp(t, false)
	b := a.newXFSBackend(xfs.NewClient(site, srv.URL, srv.Client()), newMediaHandoff(engineHandoff{a.Engine, a}))
	a.bmu.Lock()
	a.xfsBackends = map[string]*xfs.Backend{site.ID: b}
	a.bmu.Unlock()
	a.Registry.Register(xfs.Resolver{Site: site, Client: b.Client(), Premium: b.Premium})

	created := a.AddLinks([]string{"https://examplevideo.net/e/abcdefghijkl"}, "")
	if len(created) != 1 || created[0].Resolver != site.ID {
		t.Fatalf("staged %+v, want one row for the video site's client", created)
	}
	id := created[0].ID
	a.ConfirmTasks([]string{id}, confirm.Config{}, confirm.TriggerManual)
	var file string
	waitFor(t, "the download finishing", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		task := a.tasks[id]
		if task.Status == core.StatusError {
			t.Fatalf("the download failed: %s", task.Error)
		}
		file = task.File
		return task.Status == core.StatusDone
	})
	if filepath.Base(file) != "Isle of Dogs.mp4" {
		t.Errorf("saved as %s, want the video's name", file)
	}
	if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, body) {
		t.Errorf("%s does not hold the video (%v)", file, err)
	}
}

func TestEveryVideoAndImageHostGoesToTheXFSClientUnderEachOfItsDomains(t *testing.T) {
	for host, id := range map[string]string{
		"bigwarp.pro":    "bigwarp",
		"bigwarp.io":     "bigwarp",
		"lulustream.com": "lulustream",
		"luluvdo.com":    "lulustream",
		"lulu0.ovh":      "lulustream",
		"mp4upload.com":  "mp4upload",
		"imgpv.com":      "imgpv",
	} {
		site := xfsSiteFor(host)
		if site == nil || site.ID != id || site.Media == xfs.Files {
			t.Errorf("xfsSiteFor(%q) = %+v, want the %s client for its videos or pictures", host, site, id)
		}
	}
	if site := xfsSiteFor("tnmr.org"); site != nil {
		t.Errorf("the stream server tnmr.org went to %s", site.ID)
	}
}
