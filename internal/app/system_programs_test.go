package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/mediatools"
)

// systemProgramsApp is a desktop-like App with nothing on PATH and updates
// that only count, all of them in one counter.
func systemProgramsApp(t *testing.T) (*App, *atomic.Int32) {
	t.Helper()
	t.Cleanup(func() { mediatools.UseSystem(false) })
	a := autoUpdateApp(t, true)
	a.InstallMissingTools = true
	t.Setenv("KL_YTDLP", "")
	t.Setenv("KL_DENO", "")
	t.Setenv("PATH", t.TempDir())
	var fetched atomic.Int32
	a.latestYtdlp = func(context.Context, string) mediatools.Latest {
		fetched.Add(1)
		return mediatools.Latest{}
	}
	a.installYtdlp = func(context.Context, string) (mediatools.ManagedRecord, error) {
		fetched.Add(1)
		return mediatools.ManagedRecord{Version: "2026.09.01"}, nil
	}
	a.updateFFmpeg = func(context.Context, string) (mediatools.FFmpegRecord, bool, error) {
		fetched.Add(1)
		return mediatools.FFmpegRecord{Version: "N-1"}, false, nil
	}
	a.updateDeno = func(context.Context, string) (mediatools.DenoRecord, bool, error) {
		fetched.Add(1)
		return mediatools.DenoRecord{Version: "2.9.8"}, false, nil
	}
	a.mediaToolsProber().Invalidate()
	return a, &fetched
}

func switchSystemPrograms(t *testing.T, a *App, on bool) {
	t.Helper()
	if _, err := a.PatchSettings(map[string]json.RawMessage{"systemPrograms": json.RawMessage(map[bool]string{true: "true", false: "false"}[on])}); err != nil {
		t.Fatal(err)
	}
}

func TestNothingIsFetchedWhileTheSystemsProgramsRun(t *testing.T) {
	a, fetched := systemProgramsApp(t)
	switchSystemPrograms(t, a, true)

	a.autoUpdateMediaTools()
	a.StartComponentUpdate()
	waitFor(t, "Update now to finish", func() bool { return !a.ComponentUpdateState().Running })
	if _, err := a.UpdateYtdlp(t.Context()); err == nil {
		t.Error("a yt-dlp was fetched on request")
	}

	if fetched.Load() != 0 {
		t.Fatalf("GitHub was asked or a program fetched %d times", fetched.Load())
	}
	for id, r := range a.ComponentUpdateState().Results {
		if r.State != ComponentSkipped {
			t.Errorf("%s came to %q, want it skipped", id, r.State)
		}
	}
	if !a.MediaTools().System {
		t.Error("the status does not say that the system's programs run")
	}
}

func TestSwitchingBackFetchesTheMissingProgramsAtOnce(t *testing.T) {
	if mediatools.CanInstall(t.TempDir()) != nil {
		t.Skip("no yt-dlp build for this system")
	}
	a, fetched := systemProgramsApp(t)
	switchSystemPrograms(t, a, true)
	switchSystemPrograms(t, a, false)
	waitFor(t, "the missing programs to be fetched", func() bool { return fetched.Load() > 0 })
	if a.MediaTools().System {
		t.Error("the status still names the system's programs")
	}
}

func TestTheEnvironmentTurnsTheSystemsProgramsOnUntilSomebodyChooses(t *testing.T) {
	t.Setenv("KL_SYSTEM_PROGRAMS", "1")
	a, _ := systemProgramsApp(t)
	if !a.SystemPrograms() || !a.MediaTools().System {
		t.Fatal("KL_SYSTEM_PROGRAMS=1 did not count from the first start")
	}
	switchSystemPrograms(t, a, false)
	if a.SystemPrograms() {
		t.Fatal("the choice in the settings lost to the environment")
	}

	again, err := newApp(filepath.Clean(a.DataDir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { again.Close() })
	if again.SystemPrograms() {
		t.Fatal("the choice was forgotten at the next start")
	}
}

func TestTheAppsOwnProgramsRunByDefault(t *testing.T) {
	a, _ := systemProgramsApp(t)
	if a.SystemPrograms() || a.MediaTools().System {
		t.Fatal("the system's programs run without anybody asking for them")
	}
}
