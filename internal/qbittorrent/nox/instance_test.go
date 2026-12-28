package nox

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/qbittorrent"
)

func startFake(t *testing.T, mode, profile string) *Instance {
	t.Helper()
	in := Start(Options{Binary: fakeBinary(t, mode), Profile: profile, Logf: t.Logf})
	t.Cleanup(func() { _ = in.Stop() })
	return in
}

func ready(t *testing.T, in *Instance) *qbittorrent.Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := in.Ready(ctx)
	if err != nil {
		t.Fatalf("not ready: %v (status %+v)", err, in.Status())
	}
	return c
}

func TestItsQBittorrentAnswersOnLoopbackToItsOwnLoginOnly(t *testing.T) {
	profile := t.TempDir()
	in := startFake(t, fakeGood, profile)
	c := ready(t, in)
	if v, err := c.Version(context.Background()); err != nil || v != "v4.5.5" {
		t.Fatalf("Version = %q, %v", v, err)
	}
	st := in.Status()
	if st.State != StateRunning || st.Version != "4.5.5" {
		t.Fatalf("status %+v", st)
	}
	stranger, _ := qbittorrent.New("http://127.0.0.1:"+portOf(t, st), "knightloader", "guess")
	if err := stranger.Login(context.Background()); err == nil {
		t.Fatal("a wrong password was let in")
	}
}

func TestStopEndsItsQBittorrent(t *testing.T) {
	in := startFake(t, fakeGood, t.TempDir())
	ready(t, in)
	port := portOf(t, in.Status())
	if err := in.Stop(); err != nil {
		t.Fatal(err)
	}
	if st := in.Status(); st.State != StateStopped {
		t.Fatalf("status %+v", st)
	}
	if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, time.Second); err == nil {
		conn.Close()
		t.Fatal("something still answers on its port")
	}
}

func TestOneThatDiesIsStartedAgain(t *testing.T) {
	in := startFake(t, fakeCrashOnce, t.TempDir())
	ready(t, in)
	if st := in.Status(); st.Restarts != 1 || st.State != StateRunning {
		t.Fatalf("status %+v", st)
	}
}

// Outgoing connections take their local port from the ephemeral range (32768
// up on Linux, 49152 up on Windows and macOS), and one of them can hold the
// saved port by the time qBittorrent comes back.
func TestItsPortLiesBelowThePortsOutgoingConnectionsBorrow(t *testing.T) {
	for range 50 {
		p, err := pickPort()
		if err != nil {
			t.Fatal(err)
		}
		if p < 1024 || p >= 32768 {
			t.Fatalf("picked port %d", p)
		}
	}
}

func TestOneThatIgnoresTheShutdownIsEndedAnyway(t *testing.T) {
	defer func(g time.Duration) { stopGrace = g }(stopGrace)
	stopGrace = 500 * time.Millisecond
	in := startFake(t, fakeDeafToRequest, t.TempDir())
	ready(t, in)
	port := portOf(t, in.Status())
	done := make(chan error, 1)
	go func() { done <- in.Stop() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Stop did not return")
	}
	if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, time.Second); err == nil {
		conn.Close()
		t.Fatal("it still runs")
	}
}

func TestALeftoverFromALastRunIsAskedToQuitBeforeTheNextStarts(t *testing.T) {
	for name, mode := range map[string]string{
		"that answers the shutdown":  fakeGood,
		"whose answer does not come": fakeQuitsUnanswered,
	} {
		t.Run(name, func(t *testing.T) { leftoverQuitsBeforeTheNextStarts(t, mode) })
	}
}

func leftoverQuitsBeforeTheNextStarts(t *testing.T, mode string) {
	profile := t.TempDir()
	// What a crash leaves: a qBittorrent on the saved port with the saved
	// login, which nobody supervises.
	l, err := LoadLogin(profile, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.Port = freePort(t)
	if err := SaveLogin(profile, nil, l); err != nil {
		t.Fatal(err)
	}
	if err := WriteConfig(profile, Config{Port: l.Port, Username: l.Username, Password: l.Password}); err != nil {
		t.Fatal(err)
	}
	leftover := exec.Command(fakeBinary(t, mode), "--profile="+profile)
	if err := leftover.Start(); err != nil {
		t.Fatal(err)
	}
	gone := make(chan struct{})
	go func() { leftover.Wait(); close(gone) }()
	t.Cleanup(func() { leftover.Process.Kill(); <-gone })
	waitAnswers(t, l.Port)

	in := startFake(t, fakeGood, profile)
	ready(t, in)
	select {
	case <-gone:
	case <-time.After(10 * time.Second):
		t.Fatal("the leftover was not asked to quit")
	}
	if in.Status().Port != l.Port {
		t.Fatalf("the new run took port %d, not the saved %d", in.Status().Port, l.Port)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func waitAnswers(t *testing.T, port int) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond); err == nil {
			conn.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("nothing answers on %d", port)
}

func TestAProgramThatIsNotThereFailsWithItsReason(t *testing.T) {
	in := Start(Options{Binary: filepath.Join(t.TempDir(), "qbittorrent-nox"), Profile: t.TempDir()})
	t.Cleanup(func() { _ = in.Stop() })
	// Ready waits through the restarts, so it cannot tell when the first start
	// has failed. Each start hashes the WebUI password first, which a loaded
	// runner under -race stretches to seconds.
	snapshot := func() (Status, chan struct{}) {
		in.mu.Lock()
		defer in.mu.Unlock()
		return in.status, in.changed
	}
	deadline := time.After(30 * time.Second)
	st, changed := snapshot()
	for st.State != StateFailed {
		select {
		case <-changed:
		case <-deadline:
			t.Fatalf("the start has not failed, status %+v", st)
		}
		st, changed = snapshot()
	}
	if st.Detail == "" {
		t.Fatalf("status %+v", st)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := in.Ready(ctx); err == nil || !strings.Contains(err.Error(), st.Detail) {
		t.Fatalf("Ready = %v, want the reason %q", err, st.Detail)
	}
}

func TestTheProxyOfTheMomentIsInTheSettingsBeforeItStarts(t *testing.T) {
	profile := t.TempDir()
	in := Start(Options{
		Binary:  fakeBinary(t, fakeGood),
		Profile: profile,
		Version: "4.5.5",
		Proxy:   func() *Proxy { return socks },
	})
	t.Cleanup(func() { _ = in.Stop() })
	ready(t, in)
	wantLines(t, readConfig(t, profile), "Network", `Proxy\Type=SOCKS5_PW`, `Proxy\Port=41080`)
}

func TestWithAPrepareItsQBittorrentStartsTiedToNothing(t *testing.T) {
	profile := t.TempDir()
	in := Start(Options{
		Binary:  fakeBinary(t, fakeGood),
		Profile: profile,
		Version: "4.5.5",
		Prepare: func(context.Context, *qbittorrent.Client) error { return nil },
	})
	t.Cleanup(func() { _ = in.Stop() })
	ready(t, in)
	wantLines(t, readConfig(t, profile), "BitTorrent", `Session\Interface=knightloader-vpn`)
}

func TestTheStatusNamesTheProcessThatRuns(t *testing.T) {
	in := startFake(t, fakeGood, t.TempDir())
	ready(t, in)
	if pid := in.Status().PID; pid <= 0 || pid == os.Getpid() {
		t.Errorf("PID = %d", pid)
	}
}

// stranger is another program's listener on port, which keeps the passwords
// it is offered and counts the requests.
type stranger struct {
	mu        sync.Mutex
	passwords []string
	requests  int
}

func (s *stranger) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests++
	if p := r.FormValue("password"); p != "" {
		s.passwords = append(s.passwords, p)
	}
	w.WriteHeader(http.StatusForbidden)
}

func strangerOn(t *testing.T, port int) *stranger {
	t.Helper()
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	s := &stranger{}
	srv := &http.Server{Handler: s}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return s
}

func TestAPasswordOfferedToTheProgramOnItsPortIsGoodForNothing(t *testing.T) {
	profile := t.TempDir()
	l, err := LoadLogin(profile, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.Port = freePort(t)
	if err := SaveLogin(profile, nil, l); err != nil {
		t.Fatal(err)
	}
	s := strangerOn(t, l.Port)
	in := startFake(t, fakeGood, profile)
	ready(t, in)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.passwords {
		c, _ := qbittorrent.New("http://127.0.0.1:"+portOf(t, in.Status()), l.Username, p)
		if err := c.Login(context.Background()); err == nil {
			t.Fatal("the password offered to another program opens qBittorrent")
		}
	}
}

func TestAStartSaysNothingToAnotherProgramOnItsPort(t *testing.T) {
	port := freePort(t)
	s := strangerOn(t, port)
	c, err := qbittorrent.New("http://127.0.0.1:"+strconv.Itoa(port), "knightloader", "secret")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if v, err := (&Instance{}).await(ctx, c, os.Getppid(), port, nil); err == nil {
		t.Errorf("the other program passed for qBittorrent %s", v)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.requests > 0 {
		t.Errorf("it was asked %d times", s.requests)
	}
}
