package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// lastQueueRunning is the in-flight count of the newest queue state fc was
// sent, or -1 when it was sent none.
func lastQueueRunning(fc *activityFakeConn) int {
	running := -1
	for _, raw := range fc.snapshot() {
		var env struct {
			Type string     `json:"type"`
			Data QueueState `json:"data"`
		}
		if json.Unmarshal(raw, &env) == nil && env.Type == "queue" {
			running = env.Data.Running
		}
	}
	return running
}

// The shell's Stop button is enabled by the queue state's in-flight count, so
// every surface has to hear when a transfer starts or ends, not only when the
// switch is pressed.
func TestTheQueueStateFollowsTransfersStartingAndStopping(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(slow.Close)
	t.Cleanup(func() { close(release) })

	a := newQueueApp(t)
	fc := &activityFakeConn{}
	a.Hub.Add(fc)

	created := a.AddLinks([]string{slow.URL + "/big.bin"}, "Batch")
	if len(created) != 1 {
		t.Fatalf("staged %d links, want 1", len(created))
	}
	a.StartTasks(nil)
	waitFor(t, "a queue state with the started transfer in flight", func() bool {
		return lastQueueRunning(fc) == 1
	})

	a.Pause(created[0].ID)
	waitFor(t, "a queue state with nothing in flight", func() bool {
		return lastQueueRunning(fc) == 0
	})
}

// Several changes to the queue can be announced at once. Whatever order their
// messages go out in, the last one a window hears has to be the state in
// force, or its switches stay wrong until the next change.
func TestTheLastQueueStateSentIsTheOneInForce(t *testing.T) {
	a := newQueueApp(t)
	fc := &activityFakeConn{}
	a.Hub.Add(fc)

	lastHalted := func() (bool, bool) {
		halted, seen := false, false
		for _, raw := range fc.snapshot() {
			var env struct {
				Type string     `json:"type"`
				Data QueueState `json:"data"`
			}
			if json.Unmarshal(raw, &env) == nil && env.Type == "queue" {
				halted, seen = env.Data.Halted, true
			}
		}
		return halted, seen
	}
	for range 300 {
		var wg sync.WaitGroup
		for _, halted := range []bool{true, false} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				a.SetHalted(halted)
			}()
		}
		wg.Wait()
		inForce := a.Queue().Halted
		waitFor(t, "a last queue state that matches the queue", func() bool {
			last, seen := lastHalted()
			return seen && last == inForce
		})
	}
}
