package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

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

func TestAnExtractionFolderForOnePackageInTheWatchFolderIsRefused(t *testing.T) {
	t.Parallel()
	a, _, _, _, owner := groupServer(t)
	watch := t.TempDir()
	s := a.Settings.Get()
	s.WatchDir = watch
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"ids": []string{"x"}, "extractDir": filepath.Join(watch, "unpacked")})
	status, out := owner(http.MethodPost, "/api/tasks/options", string(b))
	var refusal struct {
		Code   string
		Params map[string]string
	}
	_ = json.Unmarshal(out, &refusal)
	if status != http.StatusBadRequest || refusal.Code != "pathProblem.watchOverlap" || refusal.Params["watch"] != watch {
		t.Errorf("answered %d: %s", status, out)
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
