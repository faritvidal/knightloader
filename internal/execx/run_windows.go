package execx

// Two things work differently on Windows.
//
// There is no process group to kill, so a run goes into a job object, and the
// end of the context ends the job: everything the program started, not only
// the program.
//
// A batch file is run by cmd.exe, which reads the command line it is given the
// way a shell would. A download called "x&del *&.mkv" handed to a .bat as
// %%name%% would be run, so its arguments are quoted for cmd.exe (see
// nowindow.ThroughCmd).

import (
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/junkerderprovinz/knightloader/internal/nowindow"
)

// run runs cmd to the end inside a job object that the end of cmd's context
// terminates, with a batch file handed to cmd.exe.
func run(cmd *exec.Cmd) error {
	if cmd.Err == nil {
		// A path with a folder in it still lacks the .bat or .cmd that Start
		// would add.
		found, err := exec.LookPath(cmd.Path)
		if err != nil {
			return err
		}
		cmd.Path = found
		// Windows drops dots and spaces from the end of a file name, so
		// "hook.bat. ." opens hook.bat and CreateProcess hands it to cmd.exe.
		// The extension is read off the name Windows resolves the path to.
		script, err := windows.FullPath(cmd.Path)
		if err != nil {
			return err
		}
		if nowindow.IsBatchFile(script) || strings.EqualFold(filepath.Base(script), "cmd.exe") {
			quoteSafe(cmd.Env)
		}
		if nowindow.IsBatchFile(script) {
			if err := nowindow.ThroughCmd(cmd, script); err != nil {
				return err
			}
		}
	}
	nowindow.Apply(cmd)
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job)
	cmd.Cancel = func() error { return windows.TerminateJobObject(job, 1) }
	if err := cmd.Start(); err != nil {
		return err
	}
	// Only a child started between Start and this call escapes the job, and
	// no program is that quick. If the assignment fails, os/exec still kills
	// the program itself once WaitDelay has passed.
	if proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)); err == nil {
		_ = windows.AssignProcessToJobObject(job, proc)
		windows.CloseHandle(proc)
	}
	return cmd.Wait()
}

// quoteSafe takes double quotes and line breaks out of the variables a caller
// handed over. cmd.exe fills in %KL_NAME% before it reads the line, so a quote
// in the value would end the quotes a batch file put around it, and the rest
// would run as a command.
func quoteSafe(env []string) {
	plain := strings.NewReplacer(`"`, "'", "\r", " ", "\n", " ")
	for i, kv := range env {
		if strings.HasPrefix(kv, ownPrefix) {
			env[i] = plain.Replace(kv)
		}
	}
}
