package reconnect

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// cmd without /c opens an interactive shell that reads nothing and exits 0,
// and Windows PowerShell reads a bare path as a command, so both are told to
// run the file.
func TestTheScriptFileIsRunByTheInterpreter(t *testing.T) {
	tests := []struct {
		interpreter string
		args        []string
		want        []string // FILE stands for the script's path
	}{
		{"cmd", nil, []string{"/d", "/c", "FILE"}},
		{`C:\Windows\System32\cmd.exe`, nil, []string{"/d", "/c", "FILE"}},
		{"cmd", []string{"/C"}, []string{"/C", "FILE"}},
		{"cmd", []string{"/q"}, []string{"/q", "/d", "/c", "FILE"}},
		{"powershell", nil, []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "FILE"}},
		{"powershell.exe", []string{"-File"}, []string{"-File", "FILE"}},
		{"pwsh", nil, []string{"FILE"}},
		{"/bin/sh", nil, []string{"FILE"}},
	}
	for _, tc := range tests {
		t.Run(tc.interpreter+" "+strings.Join(tc.args, " "), func(t *testing.T) {
			cfg := commandConfig()
			cfg.Method = MethodScript
			cfg.Interpreter = tc.interpreter
			cfg.InterpreterArgs = tc.args
			cfg.Script = "echo hi"
			runner := &runRecorder{}
			rc := newTestReconnector(t, cfg, &stubClient{}, runner.run, newClock())

			if err := rc.script(context.Background(), cfg, nil); err != nil {
				t.Fatal(err)
			}
			name, args := runner.last()
			if len(args) > 0 {
				args[len(args)-1] = "FILE"
			}
			if name != tc.interpreter || !slices.Equal(args, tc.want) {
				t.Errorf("ran %s %q, want %q", name, args, tc.want)
			}
		})
	}
}
