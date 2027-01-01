package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/webmark"
)

func TestAFinishedDownloadCarriesTheInternetMark(t *testing.T) {
	a, dir := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract = false })
	files := map[string]string{}
	for _, name := range []string{"setup.exe", "setup.srt", "Release/run.exe", "Release/skipped.exe"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("MZ"), 0o644); err != nil {
			t.Fatal(err)
		}
		files[name] = p
	}
	a.mu.Lock()
	a.tasks["1"] = &core.Task{ID: "1", URL: "https://host.example/setup.exe", Name: "setup.exe", Status: core.StatusRunning, Enabled: true, File: files["setup.exe"]}
	a.tasks["2"] = &core.Task{
		ID: "2", URL: "https://host.example/release", Name: "Release", Status: core.StatusRunning, Enabled: true, File: filepath.Join(dir, "Release"),
		TorrentFiles: []core.TorrentFile{{Path: "run.exe", Size: 2, Selected: true}, {Path: "skipped.exe", Size: 2}},
	}
	a.active["1"], a.active["2"] = true, true
	a.mu.Unlock()

	a.onUpdate("1", core.Update{Status: core.StatusDone, OtherFiles: []string{files["setup.srt"]}})
	a.onUpdate("2", core.Update{Status: core.StatusDone})

	for _, name := range []string{"setup.exe", "setup.srt", "Release/run.exe"} {
		deadline := time.Now().Add(10 * time.Second)
		for !webmark.Has(files[name]) {
			if time.Now().After(deadline) {
				t.Fatalf("%s carries no mark", name)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if webmark.Has(files["Release/skipped.exe"]) {
		t.Error("a file the torrent left out carries the mark")
	}
}
