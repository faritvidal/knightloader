// Package browserhost runs the container's Chromium under an account of its
// own. Docker's default seccomp profile leaves Chromium without its sandbox,
// so a page that breaks out of a renderer holds whatever the browser's account
// holds. That account owns the browser's profiles and nothing else: it can
// read neither the key nor the databases in the data folder.
//
// Only root can start a process as another account, and the server gives root
// up before it does anything else (internal/privdrop). So the host starts
// while the server is still root, takes the browser's account at once and
// waits on a socket for the server to ask for a browser.
package browserhost

import (
	"os"
	"path/filepath"
)

// UID and GID are the browser account the Dockerfile creates. The number is
// high so that no PUID meets it.
const (
	UID = 59749
	GID = 59749
)

// Arg is the first argument of a process started to be the host.
const Arg = "browser-host"

// folder is where the profiles are, inside the data folder.
const folder = "browser"

// running is written once, before main starts a goroutine.
var running *Host

// Running is the host this server started, or nil where Chromium runs as the
// server's own account.
func Running() *Host { return running }

// Prepare makes the folder of a profile and clears the lock of a browser that
// was killed with its container, which the next one would take for another
// computer's. No other browser may be running on the profile.
func Prepare(profile string) error {
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return err
	}
	for _, name := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie"} {
		_ = os.Remove(filepath.Join(profile, name))
	}
	return nil
}
