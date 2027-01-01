package nowindow

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestApplyKeepsTheCommandLine(t *testing.T) {
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /c "x.bat"`}
	Apply(cmd)
	if cmd.SysProcAttr.CmdLine != `cmd.exe /c "x.bat"` {
		t.Errorf("CmdLine is %q", cmd.SysProcAttr.CmdLine)
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Error("CREATE_NO_WINDOW is not set")
	}
}

func TestAppliedProgramStillRuns(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "echo", "ok")
	Apply(cmd)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out[:2]) != "ok" {
		t.Errorf("output is %q", out)
	}
}

func TestABatchFileGetsItsArgumentsAsText(t *testing.T) {
	bat := filepath.Join(t.TempDir(), "tool.bat")
	if err := os.WriteFile(bat, []byte("@echo off\r\necho [%1] [%2]\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := CommandContext(t.Context(), bat, "https://host.example/x?a&echo(ran", "%(title)s").Output()
	if want := "[\"https://host.example/x?a&echo(ran\"] [\"%(title)s\"]\r\n"; err != nil || string(out) != want {
		t.Errorf("the batch file printed %q (%v), want %q", out, err, want)
	}
	if err := CommandContext(t.Context(), bat, "one\r\necho two").Run(); err == nil {
		t.Error("a line break was handed to a batch file")
	}
}
