package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/coder/websocket"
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
	// Opened before the server, so it closes after it: closing the app waits
	// out its grace period while a request is still unanswered.
	a := newQueueApp(t)
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(slow.Close)
	t.Cleanup(func() { close(release) })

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

// chanConn hands every message it is sent to whoever reads the channel.
type chanConn chan []byte

func (c chanConn) Write(ctx context.Context, _ websocket.MessageType, p []byte) error {
	select {
	case c <- p:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c chanConn) CloseNow() error { return nil }

// Several changes to the queue can be announced at once. Whatever order their
// messages go out in, the last one a window hears has to be the state in
// force, or its switches stay wrong until the next change.
func TestTheLastQueueStateSentIsTheOneInForce(t *testing.T) {
	a := newQueueApp(t)
	for range 300 {
		window := make(chanConn, 64)
		a.Hub.Add(window)
		var wg sync.WaitGroup
		for _, halted := range []bool{true, false} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				a.SetHalted(halted)
			}()
		}
		wg.Wait()

		// Messages arrive in the order they were sent, so everything sent
		// before the marker is in once the marker is.
		a.Hub.Broadcast("marker", nil)
		var last QueueState
		for marker := false; !marker; {
			var env struct {
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(<-window, &env); err != nil {
				t.Fatal(err)
			}
			switch env.Type {
			case "queue":
				if err := json.Unmarshal(env.Data, &last); err != nil {
					t.Fatal(err)
				}
			case "marker":
				marker = true
			}
		}
		a.Hub.Remove(window)
		if inForce := a.Queue().Halted; last.Halted != inForce {
			t.Fatalf("the last queue state sent says halted=%v, in force is %v", last.Halted, inForce)
		}
	}
}
