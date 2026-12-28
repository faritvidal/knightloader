//go:build unix && !linux

package nox

import (
	"bufio"
	"os"
	"os/exec"
	"testing"
	"time"
)

const parentEnv = "NOX_PARENT"

// A process that starts qBittorrent and is killed takes it along.
func TestItsQBittorrentEndsWithAKilledParent(t *testing.T) {
	if os.Getenv(parentEnv) != "" {
		child := exec.Command("sleep", "60")
		child.Stdout = os.Stdout
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		afterStart(child)
		os.Stdout.WriteString("started\n")
		time.Sleep(time.Minute)
		return
	}
	parent := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	parent.Env = append(os.Environ(), parentEnv+"=1")
	out, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(out)
	if _, err := r.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	_ = parent.Process.Kill()
	// The child holds the pipe as well, so it ends once both are gone.
	ended := make(chan struct{})
	go func() {
		_, _ = r.ReadString('\n')
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Fatal("the child outlived its parent")
	}
}
