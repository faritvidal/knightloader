package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/collide"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// askingServer is a server whose downloads ask about a file in their way, with
// one.bin already in the download folder and a link to it waiting on the
// question.
func askingServer(t *testing.T) (string, *app.App, string) {
	t.Helper()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	if _, err := a.ApplySettings(settings.Settings{
		MaxConcurrent: 2, MaxPerHost: 2, DownloadDir: dir,
		CollisionPolicy: string(collide.Ask),
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "one.bin"), []byte("already here"), 0o644); err != nil {
		t.Fatal(err)
	}
	id := stage(t, a, "https://host.example/one.bin")[0].ID
	a.StartTasks([]string{id})
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, task := range tasksNow(t, srv.URL) {
			if task.ID == id && task.Waiting == core.WaitingConflict {
				return srv.URL, a, id
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("the download never waited on the file in its way")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTheConflictRouteKeepsTheExistingFile(t *testing.T) {
	t.Parallel()
	base, _, id := askingServer(t)

	code, body := postJSON(t, http.MethodPost, base+"/api/tasks/"+id+"/conflict", map[string]string{"keep": "existing"})
	if code != http.StatusNoContent {
		t.Fatalf("answered %d (%s), want 204", code, body)
	}
	for _, task := range tasksNow(t, base) {
		if task.ID == id && (task.Status != core.StatusError || task.ErrorCode != core.CodeFileExists) {
			t.Fatalf("status %q, code %q; want the download settled as skipped", task.Status, task.ErrorCode)
		}
	}

	code, _ = postJSON(t, http.MethodPost, base+"/api/tasks/"+id+"/conflict", map[string]string{"keep": "existing"})
	if code != http.StatusConflict {
		t.Errorf("a second answer got %d, want 409 for a question already answered", code)
	}
}

func TestTheConflictRouteRefusesAnAnswerItDoesNotKnow(t *testing.T) {
	t.Parallel()
	base, _, id := askingServer(t)

	code, _ := postJSON(t, http.MethodPost, base+"/api/tasks/"+id+"/conflict", map[string]string{"keep": "mine"})
	if code != http.StatusBadRequest {
		t.Errorf("answered %d, want 400", code)
	}
}
