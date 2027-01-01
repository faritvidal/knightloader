package app

import (
	"runtime"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/watch"
)

func TestADroppedJobNamingAFolderOnAnotherMachineKeepsTheUsualFolder(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows opens a folder on another machine by its path")
	}
	a := newCrawlApp(t, false)
	a.mu.Lock()
	a.tasks["1"] = &core.Task{ID: "1", URL: publicFile, Status: core.StatusCollected, Enabled: true}
	a.mu.Unlock()
	a.applyWatchJobOptions([]string{"1"}, []string{"1"}, watch.Job{Dir: `\\127.0.0.1\nothing-here\films`, Comment: "from the file"})
	task := liveTask(a, "1")
	if task.Dir != "" {
		t.Errorf("Dir = %q, want the usual folder", task.Dir)
	}
	if task.Comment != "from the file" {
		t.Errorf("Comment = %q, want the rest of the job applied", task.Comment)
	}
}
