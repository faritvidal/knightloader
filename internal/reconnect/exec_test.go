package reconnect

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/execx/execxtest"
)

func TestMain(m *testing.M) {
	execxtest.Main()
	os.Exit(m.Run())
}

// The command and the script's interpreter both run through execRunner, and a
// shutdown cancels its context. What the program started must end with it, or
// the shutdown waits for it.
func TestACancelledRunEndsWhatTheProgramStarted(t *testing.T) {
	program := execxtest.Program(t, execxtest.Spawn)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := execRunner(ctx, nil, program)
	if err == nil {
		t.Fatal("a program killed at the end of its context was reported as a success")
	}
	execxtest.AwaitGone(t, execxtest.Child(t, err.Error()))
}

func TestTheProgramIsNotGivenTheServiceKeys(t *testing.T) {
	t.Setenv("KL_TORBOX", "service-key-e41b")
	err := execRunner(context.Background(), nil, execxtest.Program(t, execxtest.ListKL))
	if err == nil || !strings.Contains(err.Error(), "KL variables:") {
		t.Fatalf("the program's listing is not in the error: %v", err)
	}
	if strings.Contains(err.Error(), "service-key-e41b") {
		t.Errorf("the program was given KL_TORBOX: %v", err)
	}
}

func TestTheProgramReadsTheRouterLoginFromItsEnvironment(t *testing.T) {
	for _, method := range []string{MethodCommand, MethodScript} {
		cfg := commandConfig()
		cfg.Method, cfg.Args, cfg.Router = method, nil, "192.168.1.1"
		cfg.Interpreter, cfg.Script = "/bin/sh", "reboot"
		runner := &runRecorder{}
		rc := newTestReconnector(t, cfg, &stubClient{checks: []step{{body: "203.0.113.9"}, {body: "198.51.100.7"}}}, runner.run, newClock())
		if _, err := rc.Do(t.Context()); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"KL_RECONNECT_USERNAME=admin", "KL_RECONNECT_PASSWORD=s3cret",
			"KL_RECONNECT_ROUTER=192.168.1.1", "KL_RECONNECT_IP=203.0.113.9",
		} {
			if !slices.Contains(runner.env, want) {
				t.Errorf("%s: %s is not in the program's environment %q", method, want, runner.env)
			}
		}
	}
	err := execRunner(t.Context(), []string{"KL_RECONNECT_ROUTER=192.168.1.1"}, execxtest.Program(t, execxtest.ListKL))
	if err == nil || !strings.Contains(err.Error(), "KL_RECONNECT_ROUTER=192.168.1.1") {
		t.Errorf("the started program lists %v", err)
	}
}

func TestAPasswordAcrossTheCutOfAProgramsOutputIsNotShown(t *testing.T) {
	const pw = "correct-horse-battery-staple"
	rc, err := New(Options{
		Config: func() Config { return Config{} },
		Run: func(context.Context, []string, string, ...string) error {
			return &outputError{err: errors.New("exit status 1"), output: strings.Repeat("x", maxCommandOutput-10) + pw}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = rc.runFor(context.Background(), Config{Password: pw, TimeoutSeconds: 5}, nil, "program", nil)
	if err == nil || strings.Contains(err.Error(), pw[:10]) {
		t.Errorf("the start of the password is in the error: %v", err)
	}
}
