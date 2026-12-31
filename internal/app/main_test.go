package app

import (
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/testenv"
	"github.com/junkerderprovinz/knightloader/internal/torrents"
	"github.com/junkerderprovinz/knightloader/internal/torrents/torrentstest"
)

// A test whose time goes into waiting out a timer calls t.Parallel, so those
// waits overlap. Such a test builds its App with newApp, and it must not swap
// a package variable such as autoConfirmSecond or idleActionPoll, or the
// other parallel tests would run with the swapped value.
func TestMain(m *testing.M) {
	if runs := os.Getenv(ytdlpRunsEnv); runs != "" {
		standInForYtdlp(runs)
		return
	}
	newTorrentClient = func(*App) torrents.Client { return torrentstest.New() }
	testenv.VolatileSQLite()
	testenv.NoDNS()
	testenv.NoYtdlp()
	HandoverAnywhere.Store(true)
	httpx.LocalServices.Store(true)
	os.Exit(m.Run())
}

// ytdlpRunsEnv makes the test binary stand in for a yt-dlp that downloads
// without an end, and names the file it adds its arguments to, with what it is
// given on standard input after them.
const ytdlpRunsEnv = "KL_TEST_YTDLP_RUNS"

func standInForYtdlp(runs string) {
	f, err := os.OpenFile(runs, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		os.Exit(1)
	}
	conf := ""
	if slices.Contains(os.Args, "--config-locations") {
		b, _ := io.ReadAll(os.Stdin)
		conf = " stdin: " + strings.TrimSpace(string(b))
	}
	_, _ = f.WriteString(strings.Join(os.Args[1:], " ") + conf + "\n")
	f.Close()
	time.Sleep(time.Minute)
}

// appBuild lets one test at a time build an App. New starts the download
// engine, whose constructor sets a variable of its logging library, and the
// race detector reports two parallel tests doing that at once.
var appBuild sync.Mutex

// newApp is New for a test that may run in parallel with others.
func newApp(dataDir string) (*App, error) {
	appBuild.Lock()
	defer appBuild.Unlock()
	return New(dataDir)
}
