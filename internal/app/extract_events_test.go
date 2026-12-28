package app

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/schedule"
	"github.com/junkerderprovinz/knightloader/internal/script"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// stepLog collects the extract.event firings of an app.
type stepLog struct {
	mu    sync.Mutex
	steps []script.Firing
}

func watchSteps(a *App) *stepLog {
	l := &stepLog{}
	a.Events.Subscribe("steps", func(f script.Firing) {
		if f.Trigger != script.TriggerExtractEvent {
			return
		}
		l.mu.Lock()
		l.steps = append(l.steps, f)
		l.mu.Unlock()
	})
	return l
}

func (l *stepLog) of(name string) []script.ExtractEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []script.ExtractEvent
	for _, f := range l.steps {
		if f.Extract.Name == name {
			out = append(out, f.Extract.Event)
		}
	}
	return out
}

func (l *stepLog) last() script.Firing {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.steps[len(l.steps)-1]
}

// queueUnpack queues base/release.zip with the worker held back, and returns
// the job and what lets the worker go.
func queueUnpack(t *testing.T, a *App, base string) (job *extractJob, release func()) {
	t.Helper()
	writeZip(t, filepath.Join(base, "release.zip"), "inside.txt", "unpacked")
	task := stageDone(t, a, "1", "release.zip")
	a.mu.Lock()
	defer a.mu.Unlock()
	a.unpackLocked().busy = true
	job = a.enqueueExtractLocked(task, filepath.Join(base, "release.zip"))
	if job == nil {
		t.Fatal("the job was not queued")
	}
	return job, func() { a.spawn(a.runExtractions) }
}

func queueHalted(a *App) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.halted
}

func saveScript(t *testing.T, a *App, code string) {
	t.Helper()
	if _, err := a.Scripts.SaveScript(script.Script{
		Name: "pause while unpacking", Trigger: script.TriggerExtractEvent, Enabled: true, Code: code,
	}); err != nil {
		t.Fatal(err)
	}
}

const pauseWhileUnpacking = `
	if (queue.unpacking > 0) {
	  queue.stop();
	} else {
	  queue.resume();
	}`

func TestEveryStepOfAnUnpackingFires(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract, s.VerifyChecksums = false, false })
	log := watchSteps(a)
	writeZip(t, filepath.Join(base, "good.zip"), "inside.txt", "unpacked")
	if err := os.WriteFile(filepath.Join(base, "broken.zip"), []byte("this is not an archive at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	for id, name := range map[string]string{"1": "good.zip", "2": "broken.zip"} {
		if err := a.StartExtraction([]string{stageDone(t, a, id, name).ID}); err != nil {
			t.Fatal(err)
		}
	}

	good := []script.ExtractEvent{script.ExtractQueued, script.ExtractStarted, script.ExtractDone}
	broken := []script.ExtractEvent{script.ExtractQueued, script.ExtractStarted, script.ExtractFailed}
	waitFor(t, "both archives reaching their end", func() bool {
		return len(log.of("good.zip")) == len(good) && len(log.of("broken.zip")) == len(broken)
	})
	if got := log.of("good.zip"); !slices.Equal(got, good) {
		t.Errorf("good.zip went through %v, want %v", got, good)
	}
	if got := log.of("broken.zip"); !slices.Equal(got, broken) {
		t.Errorf("broken.zip went through %v, want %v", got, broken)
	}
	if last := log.last(); last.Queue.Unpacking != 0 || last.Task == nil {
		t.Errorf("the last step carried %d archives still to unpack and task %v", last.Queue.Unpacking, last.Task)
	}
}

func TestACancelledUnpackingFires(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract = false })
	log := watchSteps(a)
	job, _ := queueUnpack(t, a, base)
	if err := a.AbortExtraction(job.ID); err != nil {
		t.Fatal(err)
	}
	want := []script.ExtractEvent{script.ExtractQueued, script.ExtractCancelled}
	waitFor(t, "the cancel reaching the bus", func() bool { return slices.Equal(log.of("release.zip"), want) })
}

func TestAScriptCanHoldDownloadsWhileArchivesUnpack(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract, s.VerifyChecksums = false, false })
	saveScript(t, a, pauseWhileUnpacking)

	_, release := queueUnpack(t, a, base)
	waitFor(t, "the downloads stopping", func() bool { return queueHalted(a) })
	release()
	waitFor(t, "the downloads going on", func() bool { return !queueHalted(a) })
	if j, ok := jobFor(a, "1"); !ok || j.Status != ExtractDone {
		t.Errorf("the downloads went on while the archive was %q", j.Status)
	}
}

func TestAScriptLeavesAQueueStoppedByHandAlone(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract, s.VerifyChecksums = false, false })
	log := watchSteps(a)
	a.SetHalted(true)
	saveScript(t, a, pauseWhileUnpacking+` log("ran")`)
	_, release := queueUnpack(t, a, base)
	release()
	waitFor(t, "the archive unpacking", func() bool { return len(log.of("release.zip")) == 3 })
	a.ResumeQueue()
	if !queueHalted(a) {
		t.Error("the script lifted a stop it had not made")
	}
}

func TestResumingInsideAPauseWindowLeavesTheWindowInForce(t *testing.T) {
	a, _ := newRuleApp(t, func(s *settings.Settings, _ string) {
		every := []time.Weekday{0, 1, 2, 3, 4, 5, 6}
		s.Schedule = []schedule.Entry{
			{Days: every, Start: "00:00", End: "12:00", Action: schedule.ActionPause},
			{Days: every, Start: "12:00", End: "00:00", Action: schedule.ActionPause},
		}
	})
	a.PauseQueue()
	a.ResumeQueue()
	if !queueHalted(a) {
		t.Error("the script released a queue the timetable holds")
	}
}

func TestPausingTheQueueLeavesARunningDownloadAndStoppingTakesIt(t *testing.T) {
	a := newStopApp(t, 1)
	a.mu.Lock()
	a.tasks["r1"] = &core.Task{ID: "r1", URL: "https://host.example/r1", Status: core.StatusRunning, Enabled: true}
	a.active["r1"], a.started["r1"] = true, true
	a.mu.Unlock()
	running := func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.active["r1"]
	}

	a.PauseQueue()
	if !queueHalted(a) || !running() {
		t.Fatalf("after pause: halted %v, running %v, want both", queueHalted(a), running())
	}
	a.StopQueue()
	waitFor(t, "the running download going back to the queue", func() bool { return !running() })
	if live := liveTask(a, "r1"); live.Status != core.StatusQueued {
		t.Errorf("the stopped download reads %q, want queued", live.Status)
	}
	a.ResumeQueue()
	if queueHalted(a) {
		t.Error("the queue is still halted after resume")
	}
}

func TestAScriptLeavesAStopMadeAfterItsOwnAlone(t *testing.T) {
	for name, stop := range map[string]func(*App){
		"stopped by hand": func(a *App) { a.SetHalted(true) },
		"stopped at once": func(a *App) { a.StopAll() },
		"stop mark reached": func(a *App) {
			a.SetStopMark("r1")
			a.onUpdate("r1", core.Update{Status: core.StatusDone})
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newStopApp(t, 1)
			a.mu.Lock()
			a.tasks["r1"] = &core.Task{ID: "r1", URL: "https://host.example/r1", Name: "r1", Status: core.StatusRunning, Enabled: true}
			a.active["r1"], a.started["r1"] = true, true
			a.mu.Unlock()
			a.PauseQueue()
			stop(a)
			a.ResumeQueue()
			if !queueHalted(a) {
				t.Error("the script lifted a stop it had not made")
			}
		})
	}
}

func TestAScriptsResumeStartsNothingTheDiskHasNoRoomFor(t *testing.T) {
	installVolume(t, 800*mib, true)
	a, _ := diskApp(t, func(s *settings.Settings) { s.DiskLowSpace = gib })
	a.PauseQueue()
	queueSized(a, "d1", 0)
	a.ResumeQueue()
	if running, waiting := dispatchNow(a); running["d1"] || waiting["d1"] != core.WaitingDisk {
		t.Errorf("after the resume d1 runs: %v, waits with %q, want it waiting for the disk", running["d1"], waiting["d1"])
	}
}
