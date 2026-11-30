package app

// A daily allowance is a wait, not a failure. These tests hold the wait to
// outliving the process that noticed it, so a restart over the reset picks the
// downloads back up instead of leaving the queue stopped. They also hold a
// halt set by hand apart from one the resume policy set at boot.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

// TestAQuotaHoldOutlivesTheProcess: the hold written before a restart is read
// back, and the queue the boot policy stopped starts again at the reset.
func TestAQuotaHoldOutlivesTheProcess(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	a.holdOwnQuota("keep2share", "k2s.cc", until)

	data, err := os.ReadFile(filepath.Join(dir, quotaHoldsFile))
	if err != nil {
		t.Fatalf("the hold was not written: %v", err)
	}
	var recs []quotaHoldRecord
	if err := json.Unmarshal(data, &recs); err != nil {
		t.Fatalf("the hold does not read: %v", err)
	}
	if len(recs) != 1 || recs[0].Site != "keep2share.cc" || !recs[0].Until.Equal(until) || recs[0].Resolver != "keep2share" {
		t.Fatalf("the written hold = %+v", recs)
	}
	a.Close()

	b, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	// The resume policy stopped the queue at boot, as "never" does when a
	// download was in flight.
	b.mu.Lock()
	b.halted, b.manualHalt, b.bootHalt = true, true, true
	b.mu.Unlock()

	b.restoreQuotaHolds()

	b.mu.Lock()
	held, ok := b.quotaHold["keep2share.cc"]
	b.mu.Unlock()
	if !ok || !held.until.Equal(until) || held.resolver != "keep2share" {
		t.Fatalf("the restored hold = %+v, present %v", held, ok)
	}

	b.releaseOwnQuota("keep2share.cc", until)

	b.mu.Lock()
	halted, manual, boot := b.halted, b.manualHalt, b.bootHalt
	_, stillHeld := b.quotaHold["keep2share.cc"]
	b.mu.Unlock()
	if halted || manual || boot {
		t.Errorf("the queue is still stopped (halted %v, manual %v, boot %v); the reset should start it", halted, manual, boot)
	}
	if stillHeld {
		t.Error("the hold stays after its reset")
	}
	data, err = os.ReadFile(filepath.Join(dir, quotaHoldsFile))
	if err != nil {
		t.Fatalf("the holds file went missing: %v", err)
	}
	if string(data) != "[]" {
		t.Errorf("the holds file still lists a wait: %s", data)
	}
}

// TestTheFirstReadingWithTrafficDoesNotLiftABootHalt: an account check at
// boot that finds traffic is not a quota release. Without a hold there is
// nothing to put back, and "never resume" stays the user's word.
func TestTheFirstReadingWithTrafficDoesNotLiftABootHalt(t *testing.T) {
	a := newQueueApp(t)
	a.mu.Lock()
	a.tasks["t1"] = &core.Task{ID: "t1", URL: "https://k2s.cc/file/abc/x.mp4", Status: core.StatusDone}
	a.halted, a.manualHalt, a.bootHalt = true, true, true
	a.mu.Unlock()

	a.holdOwnQuota("keep2share", "k2s.cc", time.Time{})

	a.mu.Lock()
	halted, boot := a.halted, a.bootHalt
	a.mu.Unlock()
	if !halted || !boot {
		t.Errorf("a reading with traffic and no hold lifted the boot halt (halted %v, boot %v)", halted, boot)
	}
}

// TestABootHaltLetsOtherHostsRunWhileOneIsHeld: a restart during a daily wait
// must not stop the whole queue. The held host's links keep waiting, and the
// other host's links are downloaded with their own account.
func TestABootHaltLetsOtherHostsRunWhileOneIsHeld(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	a.holdOwnQuota("keep2share", "k2s.cc", until)
	a.Close()

	b, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	b.mu.Lock()
	b.tasks["rg"] = &core.Task{ID: "rg", URL: "https://rapidgator.net/file/abc/x.mp4", Status: core.StatusQueued}
	// The resume policy stopped the queue at boot, as "never" does when a
	// download was in flight, and the daily hold was already on disk.
	b.halted, b.manualHalt, b.bootHalt = true, true, true
	b.mu.Unlock()

	b.restoreQuotaHolds()

	b.mu.Lock()
	halted, manual, boot := b.halted, b.manualHalt, b.bootHalt
	_, held := b.quotaHold["keep2share.cc"]
	b.mu.Unlock()
	if held != true {
		t.Fatal("the daily hold was not restored")
	}
	if halted || manual || boot {
		t.Errorf("the whole queue is stopped (halted %v, manual %v, boot %v); the other host should run", halted, manual, boot)
	}
}

// TestAQuotaHoldReleaseLeavesAHaltSetByHand: only the boot policy's halt is
// lifted at the reset. A stop the user asked for survives it.
func TestAQuotaHoldReleaseLeavesAHaltSetByHand(t *testing.T) {
	a := newQueueApp(t)
	until := time.Now().Add(time.Hour)
	a.mu.Lock()
	a.halted, a.manualHalt, a.bootHalt = true, true, false
	a.quotaHold["k2s.cc"] = ownQuota{until: until, resolver: "keep2share"}
	a.mu.Unlock()

	a.releaseOwnQuota("k2s.cc", until)

	a.mu.Lock()
	halted, manual := a.halted, a.manualHalt
	a.mu.Unlock()
	if !halted || !manual {
		t.Errorf("a stop set by hand was lifted at a reset (halted %v, manual %v)", halted, manual)
	}
}
