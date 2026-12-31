//go:build unix && !linux

package nox

import (
	"os/exec"
	"strconv"
	"syscall"
)

// macOS has no parent-death signal, so afterStart sets a watcher instead.
func tieToParent(cmd *exec.Cmd) {}

// afterStart starts a shell that waits for the end of its input, which comes
// when KnightLoader exits, however it exits, and then asks qBittorrent to
// quit. The proxy qBittorrent talks to ends with KnightLoader too, and its port
// is then anybody's. The returned func calls the watcher off.
func afterStart(cmd *exec.Cmd) func() {
	w := exec.Command("/bin/sh", "-c", `read -r _; kill "$1"`, "sh", strconv.Itoa(cmd.Process.Pid))
	// A Ctrl-C in the terminal goes to the whole group and would end it early.
	w.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := w.StdinPipe()
	if err != nil {
		return func() {}
	}
	if err := w.Start(); err != nil {
		in.Close()
		return func() {}
	}
	return func() {
		_ = w.Process.Kill()
		_ = w.Wait()
	}
}

func askToQuit(cmd *exec.Cmd) error { return cmd.Process.Signal(syscall.SIGTERM) }
