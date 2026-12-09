package app

import (
	"fmt"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/jd"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// lateMirrorApp is an instance at the default mirror policy, which needs a
// size before it calls two links one file, with JD's link check answered from
// a table and every start reported on the stub.
func lateMirrorApp(t *testing.T, mutate func(*settings.Settings)) (*App, *stubInspector) {
	t.Helper()
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	stub := &stubInspector{stubBackend: stubBackend{got: make(chan string, 16)}, answers: map[string]jd.LinkInfo{}}
	useJD(a, stub)
	a.Registry.Register(jd.Resolver{})
	s := settings.Settings{MaxConcurrent: 4, MaxPerHost: 4, MaxRetries: 3, DownloadDir: t.TempDir()}
	if mutate != nil {
		mutate(&s)
	}
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	return a, stub
}

// pasteUnsized stages a hoster link as a paste leaves it before the link
// check: the address for a name and no size. It goes through put, the check a
// paste is bound by, which has nothing to compare yet.
func pasteUnsized(t *testing.T, a *App, id, url string) {
	t.Helper()
	m, ok := a.put(&core.Task{ID: id, URL: url, Name: url, Package: "Example", Status: core.StatusCollected,
		Enabled: true, Resolver: "jd", Mode: core.ModeFree, CreatedAt: a.stamps.next()})
	if !ok {
		t.Fatalf("%s was folded at staging as a %s of %s, before anything was known about it", url, m.Verdict, m.Of.ID)
	}
}

const (
	hosterOne = "https://one.example/file/aaa"
	hosterTwo = "https://two.example/file/bbb"
)

var part04 = jd.LinkInfo{Availability: core.AvailOnline, Name: "example.part04.rar", Size: 1 << 30}

// The size arrives from the link check, after both links were staged. Whichever
// of the two is sized first, the earlier paste stays the download, and the
// other waits as its copy whether copies are kept or not.
func TestTwoHostersOfOneFileDownloadItOnce(t *testing.T) {
	for _, keep := range []bool{false, true} {
		for _, order := range [][]string{{"a", "b"}, {"b", "a"}} {
			t.Run(fmt.Sprintf("keep=%v sized %v", keep, order), func(t *testing.T) {
				a, stub := lateMirrorApp(t, func(s *settings.Settings) { s.KeepMirrors = keep })
				pasteUnsized(t, a, "a", hosterOne)
				pasteUnsized(t, a, "b", hosterTwo)
				stub.answers[hosterOne], stub.answers[hosterTwo] = part04, part04
				for _, id := range order {
					a.inspectHosterLinks([]string{id})
				}

				if first := liveTask(a, "a"); !first.Enabled || first.MirrorOf != "" {
					t.Errorf("the first paste is enabled=%v mirrorOf=%q, want it left as the download", first.Enabled, first.MirrorOf)
				}
				if second := liveTask(a, "b"); second.Enabled || second.MirrorOf != "a" {
					t.Errorf("the second hoster's row is enabled=%v mirrorOf=%q, want it parked as a copy of a", second.Enabled, second.MirrorOf)
				}
				a.StartTasks(nil)
				if got := collect(t, stub.got, 1); !got["a"] {
					t.Fatalf("started %v, want the first paste", got)
				}
				expectNone(t, stub.got)
			})
		}
	}
}

// A copy that is sized only once the other one runs or has finished is never
// started: the file is there, or on its way, under its own name.
func TestACopySizedAfterTheOtherStartedIsNotDownloaded(t *testing.T) {
	for _, status := range []core.Status{core.StatusRunning, core.StatusDone} {
		t.Run(string(status), func(t *testing.T) {
			a, stub := lateMirrorApp(t, nil)
			pasteUnsized(t, a, "a", hosterOne)
			pasteUnsized(t, a, "b", hosterTwo)
			a.mu.Lock()
			first := a.tasks["a"]
			first.Name, first.Size, first.Status = part04.Name, part04.Size, status
			a.started["a"] = true
			if status == core.StatusDone {
				first.Loaded = part04.Size
				// As onUpdate settles it: a finished link leaves the mirror set.
				a.forgetLinkLocked(first)
			} else {
				a.active["a"] = true
			}
			a.mu.Unlock()

			stub.answers[hosterTwo] = part04
			a.inspectHosterLinks([]string{"b"})

			if second := liveTask(a, "b"); second.Enabled || second.MirrorOf != "a" {
				t.Errorf("the late copy is enabled=%v mirrorOf=%q, want it parked as a copy of a", second.Enabled, second.MirrorOf)
			}
			a.StartTasks(nil)
			expectNone(t, stub.got)
		})
	}
}

// The mirror set lets go of a finished download so the same file can be added
// again on purpose. A copy in another package is such a second download, not a
// spare.
func TestAFinishedFileInAnotherPackageLeavesANewCopyAlone(t *testing.T) {
	a, stub := lateMirrorApp(t, nil)
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	a.mu.Lock()
	first := a.tasks["a"]
	first.Name, first.Size, first.Loaded, first.Status = part04.Name, part04.Size, part04.Size, core.StatusDone
	a.started["a"] = true
	a.forgetLinkLocked(first)
	a.tasks["b"].Package = "Again"
	a.mu.Unlock()

	stub.answers[hosterTwo] = part04
	a.inspectHosterLinks([]string{"b"})

	if second := liveTask(a, "b"); !second.Enabled || second.MirrorOf != "" {
		t.Errorf("the new copy is enabled=%v mirrorOf=%q, want it left to download", second.Enabled, second.MirrorOf)
	}
}

// The other way round: the link check could size only the second hoster's
// link, and the first one's size comes from the backend once it runs.
func TestACopyIsParkedOnceTheRunningDownloadReportsItsSize(t *testing.T) {
	a, stub := lateMirrorApp(t, nil)
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	stub.answers[hosterTwo] = part04
	a.inspectHosterLinks([]string{"a", "b"})
	a.mu.Lock()
	a.tasks["a"].Status = core.StatusRunning
	a.active["a"], a.started["a"] = true, true
	a.mu.Unlock()

	a.onUpdate("a", core.Update{Status: core.StatusRunning, Name: part04.Name, Size: part04.Size})

	if second := liveTask(a, "b"); second.Enabled || second.MirrorOf != "a" {
		t.Errorf("the waiting copy is enabled=%v mirrorOf=%q, want it parked as a copy of the running download", second.Enabled, second.MirrorOf)
	}
}

// pageSizedCopy finishes a with the exact byte count of example.part04.rar and
// sizes b as an XFS hoster page shows it, in folder dir ("" for a's folder),
// and returns the parked state of b.
func pageSizedCopy(t *testing.T, figure, dir string) core.Task {
	t.Helper()
	a, stub := lateMirrorApp(t, nil)
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	a.mu.Lock()
	first := a.tasks["a"]
	// 1.953125 GiB, which the page shows as "1.95 GB".
	first.Name, first.Size, first.Loaded, first.Status = part04.Name, 2097152000, 2097152000, core.StatusDone
	a.started["a"] = true
	a.forgetLinkLocked(first)
	a.tasks["b"].Dir = dir
	a.mu.Unlock()

	stub.answers[hosterTwo] = jd.LinkInfo{Availability: core.AvailOnline, Name: part04.Name, Size: xfs.ParseSize(figure, "GB")}
	a.inspectHosterLinks([]string{"b"})
	return liveTask(a, "b")
}

// A page shows a rounded figure, the download reports the exact count, and the
// two still name one file when they would land in one folder.
func TestAPageRoundedSizeIsFoldedIntoTheExactOneInTheSameFolder(t *testing.T) {
	if b := pageSizedCopy(t, "1.95", ""); b.Enabled || b.MirrorOf != "a" {
		t.Errorf("the copy sized from the page is enabled=%v mirrorOf=%q, want it parked as a copy of a", b.Enabled, b.MirrorOf)
	}
}

// In another folder the copy would not collide with the first, and two
// unrelated files may well share a name there.
func TestAPageRoundedSizeInAnotherFolderIsLeftAlone(t *testing.T) {
	if b := pageSizedCopy(t, "1.95", t.TempDir()); !b.Enabled || b.MirrorOf != "" {
		t.Errorf("the copy in another folder is enabled=%v mirrorOf=%q, want it left a download", b.Enabled, b.MirrorOf)
	}
}

func TestASizeBeyondThePagesRoundingIsLeftAlone(t *testing.T) {
	if b := pageSizedCopy(t, "1.85", ""); !b.Enabled || b.MirrorOf != "" {
		t.Errorf("a copy 100 MB off is enabled=%v mirrorOf=%q, want it left a download", b.Enabled, b.MirrorOf)
	}
}

// Rows saved with both sizes known, or a policy switched on later, meet the
// check when the queue gets to them: the copy that starts first keeps the file.
func TestOnlyOneOfTwoQueuedCopiesStarts(t *testing.T) {
	a, stub := lateMirrorApp(t, nil)
	a.SetHalted(true)
	for _, c := range []struct{ id, url string }{{"a", hosterOne}, {"b", hosterTwo}} {
		putTask(t, a, core.Task{ID: c.id, URL: c.url, Name: part04.Name, Size: part04.Size, Package: "Example",
			Status: core.StatusQueued, Enabled: true, Resolver: "jd", Mode: core.ModeFree})
	}
	a.mu.Lock()
	a.queue = append(a.queue, "a", "b")
	a.mu.Unlock()
	a.SetHalted(false)

	got := collect(t, stub.got, 1)
	expectNone(t, stub.got)
	started, parked := "a", "b"
	if got["b"] {
		started, parked = "b", "a"
	}
	if p := liveTask(a, parked); p.Enabled || p.MirrorOf != started {
		t.Errorf("the copy left behind is enabled=%v mirrorOf=%q, want it parked as a copy of %s", p.Enabled, p.MirrorOf, started)
	}
}

// Volumes of one archive are as large as each other by construction. Each is a
// file of its own, and losing one loses the set.
func TestPartsOfOneArchiveOfEqualSizeAllDownload(t *testing.T) {
	a, stub := lateMirrorApp(t, nil)
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	stub.answers[hosterOne] = jd.LinkInfo{Availability: core.AvailOnline, Name: "example.part03.rar", Size: 1 << 30}
	stub.answers[hosterTwo] = part04
	a.inspectHosterLinks([]string{"a", "b"})

	for _, id := range []string{"a", "b"} {
		if p := liveTask(a, id); !p.Enabled || p.MirrorOf != "" {
			t.Errorf("part %s is enabled=%v mirrorOf=%q, want every part left a download", p.Name, p.Enabled, p.MirrorOf)
		}
	}
	a.StartTasks(nil)
	if got := collect(t, stub.got, 2); !got["a"] || !got["b"] {
		t.Errorf("started %v, want both parts", got)
	}
}

// A parked copy of a part never finishes. Counted as a part of the set, it
// would hold the extraction back for ever, and handed to the extractor it
// would be the same volume twice.
func TestAParkedCopyOfAPartDoesNotHoldBackTheExtraction(t *testing.T) {
	a, _ := lateMirrorApp(t, nil)
	p1 := &core.Task{ID: "1", URL: hosterOne + "1", Name: "example.part01.rar", Status: core.StatusDone, Enabled: true}
	p2 := &core.Task{ID: "2", URL: hosterOne + "2", Name: "example.part02.rar", Status: core.StatusDone, Enabled: true}
	spare := &core.Task{ID: "3", URL: hosterTwo, Name: "example.part02.rar", Status: core.StatusCollected, MirrorOf: "2"}
	a.mu.Lock()
	a.tasks[p1.ID], a.tasks[p2.ID], a.tasks[spare.ID] = p1, p2, spare
	set := a.volumeSetLocked(p2)
	target, _ := a.extractCandidateLocked(p2)
	a.mu.Unlock()
	if len(set) != 2 {
		t.Errorf("the set has %d parts, want 2: the spare copy is not a part of its own", len(set))
	}
	if target == nil || target.ID != p1.ID {
		t.Errorf("the extraction opens %v, want the first volume once both parts are here", target)
	}
}

// The switch that releases a parked copy is only offered while copies are
// kept, so a copy parked late with copies switched off stays where it is when
// the download dies.
func TestALateCopyIsNotReleasedWhileCopiesAreNotKept(t *testing.T) {
	a, stub := lateMirrorApp(t, func(s *settings.Settings) { s.MirrorFailover = true })
	a.SetHalted(true)
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	stub.answers[hosterOne], stub.answers[hosterTwo] = part04, part04
	a.inspectHosterLinks([]string{"a", "b"})
	if liveTask(a, "b").MirrorOf != "a" {
		t.Fatal("the second hoster's row was not parked, so this test is not looking at a late copy")
	}
	killTask(t, a, "a", true, "rapidgator: error code 7731")
	if released := releasedMirror(t, a); released != nil {
		t.Errorf("released %s with copies switched off", released.ID)
	}
}
