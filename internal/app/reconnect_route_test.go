package app

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/reconnect"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// fixedAddress answers every address check with the same address.
type fixedAddress struct{}

func (fixedAddress) Do(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("203.0.113.9"))}, nil
}

// reconnectCountingApp has a reconnect set up whose command only counts how
// often it was run.
func reconnectCountingApp(t *testing.T) (*App, *atomic.Int32) {
	t.Helper()
	cfg := reconnect.Config{
		Method: reconnect.MethodCommand, Command: "reconnect-router",
		CheckURL: "http://check.example/ip", IntervalSeconds: 5, TimeoutSeconds: 5,
	}
	a := retryApp(t, func(s *settings.Settings) { s.Reconnect = cfg })
	var runs atomic.Int32
	rc, err := reconnect.New(reconnect.Options{
		Config: func() reconnect.Config { return cfg },
		HTTP:   fixedAddress{},
		Run: func(context.Context, string, ...string) error {
			runs.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	a.Reconnector = rc
	return a, &runs
}

// A new router address changes nothing for a download that reached the hoster
// from a proxy or the VPN, and the reconnect would drop every other download
// and the tunnel with it.
func TestALimitOnAProxiedDownloadDoesNotReconnectTheRouter(t *testing.T) {
	for _, tc := range []struct {
		connection string
		want       bool
	}{
		{"", true},
		{"one", false},
		{vpnRouteID, false},
	} {
		t.Run("connection "+tc.connection, func(t *testing.T) {
			a, runs := reconnectCountingApp(t)
			runningOn(a, "t1", plainHost, simpleResolverID)
			a.mu.Lock()
			a.tasks["t1"].Connection = tc.connection
			a.mu.Unlock()

			a.onUpdate("t1", core.Update{Status: core.StatusError, Err: "download limit reached", Reason: core.ReasonLimit, Retry: time.Minute})

			deadline := time.Now().Add(2 * time.Second)
			for runs.Load() == 0 && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			if got := runs.Load() > 0; got != tc.want {
				t.Errorf("router reconnected: %v, want %v", got, tc.want)
			}
		})
	}
}
