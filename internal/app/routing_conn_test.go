package app

import (
	"context"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/engine"
	"github.com/junkerderprovinz/knightloader/internal/proxycfg"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// The wiring between proxycfg and dispatch: without a caller for NewPicker, a
// connection can be added, filtered, ordered and switched on while every
// download still leaves by the machine's own address.
func TestConfiguredConnectionCarriesTheDownload(t *testing.T) {
	a := newQueueApp(t)
	if _, err := a.ApplySettings(settings.Settings{
		MaxConcurrent: 4, MaxPerHost: 4, DownloadDir: t.TempDir(),
		Connections: []proxycfg.Entry{{
			ID: "one", Kind: proxycfg.KindHTTP, Host: "proxy.invalid", Port: 8080, Enabled: true,
		}},
	}); err != nil {
		t.Fatal(err)
	}

	task := &core.Task{ID: "x", URL: "https://host.example/f.bin", Enabled: true}
	a.mu.Lock()
	route, id, err := a.routeForLocked(task, "host.example")
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	if id != "one" {
		t.Fatalf("connection = %q, want the configured one", id)
	}
	if route.Host != "proxy.invalid:8080" {
		t.Errorf("route host = %q, want the proxy's", route.Host)
	}
}

// An install with no proxy configured is not handed a half-built route for one.
func TestNoConnectionsMeansTheMachineItself(t *testing.T) {
	a := newQueueApp(t)
	task := &core.Task{ID: "x", URL: "https://host.example/f.bin", Enabled: true}
	a.mu.Lock()
	route, id, err := a.routeForLocked(task, "host.example")
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	if id != "" || route.Host != "" {
		t.Errorf("got connection %q host %q; with no connections configured both must be empty", id, route.Host)
	}
}

// A connection picked on one download is not overruled by the round-robin.
func TestTheTaskOwnChoiceWins(t *testing.T) {
	a := newQueueApp(t)
	if _, err := a.ApplySettings(settings.Settings{
		MaxConcurrent: 4, MaxPerHost: 4, DownloadDir: t.TempDir(),
		Connections: []proxycfg.Entry{
			{ID: "a", Kind: proxycfg.KindHTTP, Host: "a.invalid", Port: 1, Enabled: true},
			{ID: "b", Kind: proxycfg.KindHTTP, Host: "b.invalid", Port: 2, Enabled: true},
		},
	}); err != nil {
		t.Fatal(err)
	}

	task := &core.Task{ID: "x", URL: "https://host.example/f.bin", Enabled: true, Connection: "b"}
	a.mu.Lock()
	route, id, err := a.routeForLocked(task, "host.example")
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	if id != "b" || route.Host != "b.invalid:2" {
		t.Errorf("got %q / %q, want the connection the task named", id, route.Host)
	}
}

// fullProxyApp has one proxy that takes a single download, and that download
// running on it.
func fullProxyApp(t *testing.T) *App {
	t.Helper()
	a := newQueueApp(t)
	if _, err := a.ApplySettings(settings.Settings{
		MaxConcurrent: 4, MaxPerHost: 4, DownloadDir: t.TempDir(),
		Connections: []proxycfg.Entry{{
			ID: "one", Kind: proxycfg.KindSOCKS5, Host: "proxy.invalid", Port: 1080, Enabled: true, MaxDownloads: 1,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.tasks["busy"] = &core.Task{ID: "busy", URL: "https://host.example/a.bin", Enabled: true, Connection: "one"}
	a.active["busy"] = true
	a.mu.Unlock()
	return a
}

func TestADownloadWaitsWhileItsProxyIsFull(t *testing.T) {
	a := fullProxyApp(t)

	got := dispatchQueued(a, &core.Task{ID: "x", URL: "https://host.example/b.bin", Status: core.StatusQueued, Enabled: true})
	a.mu.Lock()
	active := a.active["x"]
	a.mu.Unlock()

	if active || got.Waiting != core.WaitingConnection {
		t.Errorf("active %v, waiting %q, connection %q; want it queued, waiting for the proxy", active, got.Waiting, got.Connection)
	}
}

func TestADownloadOnASocks4ProxyFailsInsteadOfGoingOutDirectly(t *testing.T) {
	a := newQueueApp(t)
	if _, err := a.ApplySettings(settings.Settings{
		MaxConcurrent: 4, MaxPerHost: 4, DownloadDir: t.TempDir(),
		Connections: []proxycfg.Entry{{
			ID: "one", Kind: proxycfg.KindSOCKS4, Host: "proxy.invalid", Port: 1080, Enabled: true,
		}},
	}); err != nil {
		t.Fatal(err)
	}

	got := dispatchQueued(a, &core.Task{ID: "x", URL: "https://host.example/b.bin", Status: core.StatusQueued, Enabled: true})
	a.mu.Lock()
	active := a.active["x"]
	a.mu.Unlock()

	if active || got.Status != core.StatusError || got.ErrorCode != core.CodeConnectionUnusable {
		t.Errorf("active %v, status %q, code %q; want it failed with the connection named", active, got.Status, got.ErrorCode)
	}
}

func TestAHandedOverLinkWaitsForItsProxyToHaveRoom(t *testing.T) {
	a := fullProxyApp(t)
	a.mu.Lock()
	a.tasks["x"] = &core.Task{ID: "x", URL: "https://debrid.example/b", Enabled: true}
	a.active["x"] = true
	a.mu.Unlock()

	type built struct {
		job engine.Job
		err error
	}
	done := make(chan built, 1)
	go func() {
		a.mu.Lock()
		job, err := a.handedJobLocked(context.Background(), "x", "https://host.example/b.bin", nil, 1)
		a.mu.Unlock()
		done <- built{job, err}
	}()

	select {
	case b := <-done:
		t.Fatalf("got route %q, %v while the proxy was full; want it to wait", b.job.Route, b.err)
	case <-time.After(300 * time.Millisecond):
	}

	a.mu.Lock()
	delete(a.active, "busy")
	a.mu.Unlock()
	select {
	case b := <-done:
		if b.err != nil || b.job.Route.ID != "one" {
			t.Errorf("got route %q, %v; want the proxy once it had room", b.job.Route, b.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the link was still waiting after the proxy had room")
	}
}

func TestAHandedOverLinkStopsWaitingWhenItsDownloadIsStopped(t *testing.T) {
	a := fullProxyApp(t)
	a.mu.Lock()
	a.tasks["x"] = &core.Task{ID: "x", URL: "https://debrid.example/b", Enabled: true}
	a.active["x"] = true
	a.mu.Unlock()

	done := make(chan error, 1)
	go func() {
		a.mu.Lock()
		_, err := a.handedJobLocked(context.Background(), "x", "https://host.example/b.bin", nil, 1)
		a.mu.Unlock()
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	a.mu.Lock()
	delete(a.active, "x")
	a.mu.Unlock()

	select {
	case err := <-done:
		if err == nil {
			t.Error("a stopped download was handed a job")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the link kept waiting after its download was stopped")
	}
}

// A proxy a hoster refused is passed over for that hoster's next downloads
// while another connection may carry them.
func TestAProxyTheHosterRefusedIsPassedOverForThatHoster(t *testing.T) {
	a := retryApp(t, func(s *settings.Settings) {
		s.Connections = []proxycfg.Entry{
			{ID: "one", Kind: proxycfg.KindHTTP, Host: "one.invalid", Port: 8080, Enabled: true},
			{ID: "two", Kind: proxycfg.KindHTTP, Host: "two.invalid", Port: 8080, Enabled: true},
		}
	})
	runningOn(a, "t1", plainHost, simpleResolverID)
	a.mu.Lock()
	a.tasks["t1"].Connection = "one"
	a.mu.Unlock()

	a.onUpdate("t1", core.Update{Status: core.StatusError, Err: "403 Forbidden"})

	a.mu.Lock()
	defer a.mu.Unlock()
	for i := 0; i < 3; i++ {
		next := &core.Task{ID: "next", URL: "https://" + plainHost + "/b.bin", Enabled: true}
		if _, id, err := a.routeForLocked(next, plainHost); err != nil || id != "two" {
			t.Fatalf("pick %d = %q, %v; want the proxy the hoster has not refused", i, id, err)
		}
	}
}
