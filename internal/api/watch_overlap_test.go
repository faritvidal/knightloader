package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/feed"
	"github.com/junkerderprovinz/knightloader/internal/rules"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

func TestASaveThatPutsTheWatchFolderAmongTheDownloadsIsRefused(t *testing.T) {
	t.Parallel()
	a, downloads, category, _, owner := groupServer(t)
	watch := t.TempDir()
	body := func(v map[string]any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	if status, out := owner(http.MethodPatch, "/api/settings", body(map[string]any{"watchDir": watch})); status != http.StatusOK {
		t.Fatalf("a folder apart from the downloads answered %d: %s", status, out)
	}
	for _, c := range []struct {
		field string
		patch map[string]any
	}{
		{"watchDir", map[string]any{"watchDir": filepath.Join(downloads, "watch")}},
		{"watchDir", map[string]any{"watchDir": category}},
		{"downloadDir", map[string]any{"downloadDir": watch}},
		{"extractTo", map[string]any{"extractTo": filepath.Join(watch, "unpacked")}},
		{"extractMoveTo", map[string]any{"extractMoveTo": watch}},
		{"packagizer.rules.0.action.downloadDir", map[string]any{"packagizer": rules.Set{Rules: []rules.Rule{
			{Action: rules.Action{DownloadDir: filepath.Join(watch, "<jd:packagename>")}},
		}}}},
		{"feeds.0.dir", map[string]any{"feeds": []feed.Subscription{{URL: "https://192.0.2.10/rss.xml", Dir: watch}}}},
	} {
		status, out := owner(http.MethodPatch, "/api/settings", body(c.patch))
		var refusal struct {
			Code, Field string
			Params      map[string]string
		}
		_ = json.Unmarshal(out, &refusal)
		if status != http.StatusBadRequest || refusal.Code != "pathProblem.watchOverlap" || refusal.Field != c.field || refusal.Params["watch"] == "" {
			t.Errorf("%v answered %d: %s", c.patch, status, out)
		}
	}
	if got := a.Settings.Get(); got.WatchDir != watch || got.DownloadDir != downloads {
		t.Errorf("stored watch folder %q and download folder %q after the refusals", got.WatchDir, got.DownloadDir)
	}
}

func TestAPickedFolderInTheWatchFolderIsRefused(t *testing.T) {
	t.Parallel()
	a, _, _, _, owner := groupServer(t)
	watch := t.TempDir()
	s := a.Settings.Get()
	s.WatchDir = watch
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	picked := filepath.Join(watch, "films")
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/tasks/options", map[string]any{"ids": []string{"x"}, "extractDir": picked}},
		{http.MethodPost, "/api/tasks/options", map[string]any{"ids": []string{"x"}, "dir": picked}},
		{http.MethodPost, "/api/links", map[string]any{"links": "https://host.example/film.bin", "dir": picked}},
		{http.MethodPut, "/api/feeds/subscriptions", []feed.Subscription{{URL: "https://192.0.2.10/rss.xml", Dir: picked}}},
	} {
		b, _ := json.Marshal(c.body)
		status, out := owner(c.method, c.path, string(b))
		var refusal struct {
			Code   string
			Params map[string]string
		}
		_ = json.Unmarshal(out, &refusal)
		if status != http.StatusBadRequest || refusal.Code != "pathProblem.watchOverlap" || refusal.Params["watch"] != watch {
			t.Errorf("%s with %s answered %d: %s", c.path, b, status, out)
		}
	}
	if n := len(a.Tasks()); n != 0 {
		t.Errorf("%d links were added all the same", n)
	}
}

func TestAnOverlapSavedEarlierStaysAndIsListed(t *testing.T) {
	t.Parallel()
	a, downloads, _, _, owner := groupServer(t)
	s := a.Settings.Get()
	s.WatchDir = filepath.Join(downloads, "watch")
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	status, out := owner(http.MethodPatch, "/api/settings", `{"maxConcurrent":3}`)
	var got struct {
		WatchDir      string
		WatchOverlaps []settings.WatchOverlap
	}
	if status != http.StatusOK || json.Unmarshal(out, &got) != nil {
		t.Fatalf("another setting answered %d: %s", status, out)
	}
	if got.WatchDir != s.WatchDir || len(got.WatchOverlaps) != 1 || got.WatchOverlaps[0].Dir != downloads {
		t.Errorf("watch folder %q with overlaps %+v", got.WatchDir, got.WatchOverlaps)
	}
}
