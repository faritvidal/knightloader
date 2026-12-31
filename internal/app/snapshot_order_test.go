package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

// TestARemovalDuringASnapshotArrivesAfterIt checks that a stream which takes
// the task list never sees a change queued ahead of that list, where the
// list would then overwrite it.
func TestARemovalDuringASnapshotArrivesAfterIt(t *testing.T) {
	t.Parallel()
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.mu.Lock()
	a.tasks["1"] = &core.Task{ID: "1", URL: "https://host.example/a.bin", Status: core.StatusCollected}
	a.mu.Unlock()

	fc := &activityFakeConn{}
	removed := make(chan struct{})
	a.WithTasks(func(tasks []*core.Task) {
		a.Hub.Add(fc)
		go func() {
			a.Remove("1", EraseNothing)
			close(removed)
		}()
		time.Sleep(200 * time.Millisecond)
		a.Hub.SendTo(fc, "snapshot", tasks)
	})
	<-removed

	var order []string
	waitFor(t, "the snapshot and the removal arrived", func() bool {
		order = order[:0]
		for _, raw := range fc.snapshot() {
			var env struct{ Type string }
			_ = json.Unmarshal(raw, &env)
			if env.Type == "snapshot" || env.Type == "removed" {
				order = append(order, env.Type)
			}
		}
		return len(order) == 2
	})
	if order[0] != "snapshot" {
		t.Errorf("arrived in the order %v, want the snapshot first", order)
	}
}
