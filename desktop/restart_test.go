package main

import (
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func TestARestartWaitsOnlyForAPreviousThatStillRuns(t *testing.T) {
	ended := exec.Command(os.Args[0], "-test.run=^$")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	waitForPrevious([]string{"program"})
	waitForPrevious([]string{"program", afterFlag, "not-a-number"})
	waitForPrevious([]string{"program", afterFlag, strconv.Itoa(ended.Process.Pid)})
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("waited %v for programs that are not running", took)
	}
}

func TestARestartStartsThisProgramWhenAnotherAppImageStartedIt(t *testing.T) {
	t.Setenv("APPIMAGE", "/home/jane/Applications/Editor.AppImage")
	t.Setenv("APPDIR", t.TempDir())
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := restartTarget(); err != nil || got != exe {
		t.Errorf("a restart starts %q (%v), want this program at %q", got, err, exe)
	}
}

// A restart comes from a click in the window, so the new version opens it
// again even where the window usually starts hidden in the tray.
func TestOnlyARestartSaysItFollowsAnotherProgram(t *testing.T) {
	if restarted, _ := waitForPrevious([]string{"program"}); restarted {
		t.Error("a plain start counts as a restart")
	}
	gone := strconv.Itoa(os.Getpid() + 1_000_000)
	if restarted, unlocked := waitForPrevious([]string{"program", afterFlag, gone}); !restarted || unlocked {
		t.Error("a start with --after does not count as a plain restart")
	}
	if restarted, unlocked := waitForPrevious([]string{"program", afterFlag, gone, unlockedFlag}); !restarted || !unlocked {
		t.Error("a start after an unlock does not expect the key")
	}
	if restarted, unlocked := waitForPrevious([]string{"program", afterFlag, gone, "--other"}); restarted || unlocked {
		t.Error("an unknown fourth argument counts as a restart")
	}
}
