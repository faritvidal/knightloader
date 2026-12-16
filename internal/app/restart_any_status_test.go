package app

import (
	"context"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/extract"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// stuckRows puts one waiting, one running and one paused download of backend
// "spy" in the list, each with bytes loaded and a route chosen. They are
// disabled so the dispatcher leaves them where a reset puts them.
func stuckRows(t *testing.T) (*App, *removalSpy) {
	t.Helper()
	a := newQueueApp(t)
	spy := &removalSpy{removed: map[string]bool{}}
	withBackend(a, "spy", spy)
	for id, status := range map[string]core.Status{
		"waiting": core.StatusQueued, "running": core.StatusRunning, "paused": core.StatusPaused,
	} {
		putTask(t, a, core.Task{ID: id, URL: "https://host.example/" + id + ".bin", Name: id + ".bin",
			Resolver: "spy", Mode: core.ModePremium, Status: status, Loaded: 5, Size: 10})
	}
	a.mu.Lock()
	a.queue = append(a.queue, "waiting")
	a.active["running"] = true
	a.started["running"] = true
	a.started["paused"] = true
	a.mu.Unlock()
	return a, spy
}

func TestResettingNamedDownloadsStartsThemOverWhateverTheirState(t *testing.T) {
	a, spy := stuckRows(t)
	ids := []string{"waiting", "running", "paused"}

	a.RestartTasks(ids)

	removed := spy.removals()
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, id := range ids {
		got := a.tasks[id]
		if got.Status != core.StatusQueued {
			t.Errorf("%s: status %q after a reset, want queued", id, got.Status)
		}
		if got.Loaded != 0 || got.Resolver != "" {
			t.Errorf("%s: loaded %d and resolver %q after a reset, want both cleared", id, got.Loaded, got.Resolver)
		}
		if _, ok := removed[id]; !ok {
			t.Errorf("%s: the backend was not told to let go of the old transfer", id)
		}
		if a.active[id] || a.started[id] {
			t.Errorf("%s: still counted as transferring after a reset", id)
		}
		if n := len(slices.DeleteFunc(slices.Clone(a.queue), func(q string) bool { return q != id })); n != 1 {
			t.Errorf("%s: in the wait queue %d times, want once", id, n)
		}
	}
}

func TestResettingAllFailedDownloadsLeavesWaitingRunningAndPausedOnesAlone(t *testing.T) {
	a, spy := stuckRows(t)

	a.RestartTasks(nil)

	if removed := spy.removals(); len(removed) > 0 {
		t.Errorf("the backend was told to drop %v", removed)
	}
	want := map[string]core.Status{"waiting": core.StatusQueued, "running": core.StatusRunning, "paused": core.StatusPaused}
	for id, status := range want {
		if got := liveTask(a, id); got.Status != status || got.Loaded != 5 {
			t.Errorf("%s: status %q with %d bytes, want %q with 5", id, got.Status, got.Loaded, status)
		}
	}
}

func TestResettingADownloadBeingUnpackedCancelsTheUnpacking(t *testing.T) {
	for _, status := range []ExtractStatus{ExtractQueued, ExtractRunning} {
		t.Run(string(status), func(t *testing.T) {
			a := newQueueApp(t)
			withBackend(a, "spy", &removalSpy{removed: map[string]bool{}})
			putTask(t, a, core.Task{ID: "set", URL: "https://host.example/set.rar", Name: "set.rar",
				Resolver: "spy", Status: core.StatusExtracting, Loaded: 10, Size: 10})
			cancelled := false
			a.mu.Lock()
			st := a.unpackLocked()
			// A busy worker is what a running job has, and it keeps the test's
			// job from being picked up by a real one.
			st.busy = true
			job := &extractJob{ExtractJob: ExtractJob{ID: "job", TaskID: "set", Status: status, Parts: []string{"set"}}}
			if status == ExtractRunning {
				job.cancel = func() { cancelled = true }
			}
			st.jobs[job.ID] = job
			st.order = append(st.order, job.ID)
			a.mu.Unlock()

			a.RestartTasks([]string{"set"})

			a.mu.Lock()
			jobStatus := job.Status
			a.mu.Unlock()
			if status == ExtractRunning && !cancelled {
				t.Error("the running unpacking was not cancelled")
			}
			if status == ExtractQueued && jobStatus != ExtractCancelled {
				t.Errorf("the waiting unpacking is %q, want cancelled", jobStatus)
			}
			if got := liveTask(a, "set"); got.Status != core.StatusQueued || got.Loaded != 0 {
				t.Errorf("status %q with %d bytes after a reset, want queued with none", got.Status, got.Loaded)
			}
		})
	}
}

func TestADownloadResetWhileUnpackingIsUnpackedAgainEvenIfItFinishesFirst(t *testing.T) {
	a, _ := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract = true })
	withBackend(a, "spy", &removalSpy{removed: map[string]bool{}})
	putTask(t, a, core.Task{ID: "set", URL: "https://host.example/set.zip", Name: "set.zip",
		Resolver: "spy", Status: core.StatusExtracting, Loaded: 10, Size: 10})
	a.mu.Lock()
	st := a.unpackLocked()
	st.busy = true
	old := &extractJob{ExtractJob: ExtractJob{ID: "old", TaskID: "set", Status: ExtractRunning, Parts: []string{"set"}},
		cancel: func() {}}
	st.jobs[old.ID] = old
	st.order = append(st.order, old.ID)
	a.mu.Unlock()

	a.RestartTasks([]string{"set"})

	// The new download lands before the worker has wound the old unpacking up.
	a.mu.Lock()
	task := a.tasks["set"]
	task.Status, task.Resolver = core.StatusDone, "spy"
	queued := a.extractNowLocked(task, a.Settings.Get()) != nil
	a.mu.Unlock()
	if !queued {
		t.Fatal("the finished download was not queued for unpacking")
	}

	a.settleExtraction(old.ID, extract.Options{}, nil, nil, context.Canceled)

	a.mu.Lock()
	defer a.mu.Unlock()
	if got := a.tasks["set"].Status; got != core.StatusExtracting {
		t.Errorf("status %q once the old unpacking settled, want extracting", got)
	}
	if !a.unpackingLocked("set") {
		t.Error("the new unpacking is gone once the old one settled")
	}
}
