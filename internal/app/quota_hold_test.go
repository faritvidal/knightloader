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
	"github.com/junkerderprovinz/knightloader/internal/resolver/keep2share"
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

// TestARestoredHoldKeepsTheStartPolicyHalt: reading a hold back at boot keeps
// only its own host out of routing. A queue that resumeOnStart stopped stays
// stopped for every other host.
func TestARestoredHoldKeepsTheStartPolicyHalt(t *testing.T) {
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
	if !held {
		t.Fatal("the daily hold was not restored")
	}
	if !halted || !manual || !boot {
		t.Errorf("restoring a hold lifted the start-policy halt (halted %v, manual %v, boot %v)", halted, manual, boot)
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

// TestALearnedAllowanceOutlivesTheProcess: what Keep2Share's readings taught
// about the daily allowance is written to the data folder and read back.
func TestALearnedAllowanceOutlivesTheProcess(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	al := keep2share.Allowance{Period: time.Date(2026, 12, 1, 5, 59, 59, 0, time.UTC), DayMax: 50_000_000_000}
	a.saveAllowance("keep2share.cc", al)
	a.Close()

	b, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	got := b.loadAllowance("keep2share.cc")
	if !got.Period.Equal(al.Period) || got.DayMax != al.DayMax {
		t.Errorf("read back %+v, want %+v", got, al)
	}
	if other := b.loadAllowance("k2s.cc"); other.Total() != 0 {
		t.Errorf("another site read back %+v", other)
	}
}

// TestALinkHeldForTheDailyQuotaSaysSo: a link that waits because its host's
// daily traffic is spent reads as short of traffic, not as an account
// problem. Other hosts, and the same host once the refill is past, keep the
// account reason.
func TestALinkHeldForTheDailyQuotaSaysSo(t *testing.T) {
	a := newQueueApp(t)
	k2s := "https://k2s.cc/file/abc123/x.mp4"
	a.holdOwnQuota("keep2share", "k2s.cc", time.Now().Add(time.Hour))

	a.mu.Lock()
	held, other := a.accountWaitLocked(k2s), a.accountWaitLocked("https://rapidgator.net/file/abc")
	a.quotaHold["keep2share.cc"] = ownQuota{until: time.Now().Add(-time.Minute), resolver: "keep2share"}
	past := a.accountWaitLocked(k2s)
	a.mu.Unlock()

	if held != core.WaitingQuota {
		t.Errorf("a link held for the daily quota waits with %q, want %q", held, core.WaitingQuota)
	}
	if other != core.WaitingAccount {
		t.Errorf("another host's link waits with %q, want %q", other, core.WaitingAccount)
	}
	if past != core.WaitingAccount {
		t.Errorf("a link whose refill is past waits with %q, want %q", past, core.WaitingAccount)
	}
}
