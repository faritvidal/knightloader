package app

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/feed"
	"github.com/junkerderprovinz/knightloader/internal/rules"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/watch"
)

// A crawljob says where to put the download, how urgently and in how many
// pieces, and all of that has to survive the way to the task.
func TestADroppedJobsIntentReachesTheTasks(t *testing.T) {
	a := newCrawlApp(t, false)
	dest := t.TempDir()
	priority := 2
	extract := false

	a.stageWatchJob(watch.Job{
		URLs:      []string{"https://host.example/one.bin"},
		Package:   "From The Share",
		Dir:       dest,
		Passwords: []string{"first", "second"},
		Priority:  &priority,
		Chunks:    4,
		Comment:   "dropped in by the box",
		Extract:   &extract,
	})

	tasks := a.Tasks()
	if len(tasks) != 1 {
		t.Fatalf("staged %d tasks, want 1", len(tasks))
	}
	got := tasks[0]
	if got.Package != "From The Share" {
		t.Errorf("Package = %q, want the name the file gave", got.Package)
	}
	if got.Dir != dest {
		t.Errorf("Dir = %q, want the destination the file gave", got.Dir)
	}
	if got.Password != "first" {
		t.Errorf("Password = %q, want the first the file listed", got.Password)
	}
	if got.Priority != priority {
		t.Errorf("Priority = %d, want %d", got.Priority, priority)
	}
	if got.Chunks != 4 {
		t.Errorf("Chunks = %d, want 4", got.Chunks)
	}
	if got.Comment != "dropped in by the box" {
		t.Errorf("Comment = %q, want the file's note", got.Comment)
	}
	if got.AutoExtract == nil || *got.AutoExtract {
		t.Errorf("AutoExtract = %v, want the file's explicit no", got.AutoExtract)
	}
	if !got.Enabled {
		t.Error("Enabled = false for a job that never asked for the links to be parked")
	}
	// The second password is no use to this task and every use to the next
	// archive from the same source, so it is kept.
	if pw := a.Settings.Get().ArchivePasswords; len(pw) == 0 {
		t.Error("the passwords the file carried were not kept for later archives")
	}
}

// enabled=false in a dropped file parks the links, or a batch staged to wait
// starts downloading unattended.
func TestADisabledDroppedJobIsParked(t *testing.T) {
	a := newCrawlApp(t, false)
	a.stageWatchJob(watch.Job{
		URLs:      []string{"https://host.example/one.bin"},
		Disabled:  true,
		AutoStart: true, // contradicted by the parked flag, which has to win
	})

	tasks := a.Tasks()
	if len(tasks) != 1 {
		t.Fatalf("staged %d tasks, want 1", len(tasks))
	}
	if tasks[0].Enabled {
		t.Fatal("Enabled = true, want the links parked as the file asked")
	}
}

// A dropped file naming one output file would otherwise rename every task it
// created and point the whole batch at one destination.
func TestAFileNameIsOnlyTakenFromASingleLinkJob(t *testing.T) {
	a := newCrawlApp(t, false)
	a.stageWatchJob(watch.Job{
		URLs:     []string{"https://host.example/one.bin", "https://host.example/two.bin"},
		Filename: "the-one-name.bin",
	})
	for _, task := range a.Tasks() {
		if task.Filename == "the-one-name.bin" {
			t.Fatalf("%s took the file name of a two-link job", task.URL)
		}
	}
}

// A crawljob's filename= goes the way a typed rename does, so a name past what
// a file system holds is cut rather than left to fail when the download ends.
func TestADroppedJobsLongFileNameIsCut(t *testing.T) {
	a := newCrawlApp(t, false)
	long := "scan-" + strings.Repeat("報", 100) + ".pdf"
	a.stageWatchJob(watch.Job{
		URLs:     []string{"https://host.example/scan.pdf"},
		Filename: long,
	})
	tasks := a.Tasks()
	if len(tasks) != 1 {
		t.Fatalf("staged %d tasks, want 1", len(tasks))
	}
	if got, want := tasks[0].Filename, rules.FileSegment(long); got != want {
		t.Errorf("Filename = %q (%d bytes), want %q", got, len(got), want)
	}
}

// Both the configured folder and the one from the environment are polled.
func TestEveryConfiguredDropFolderIsWatched(t *testing.T) {
	a := newCrawlApp(t, false)
	one, two := t.TempDir(), t.TempDir()
	t.Setenv(envWatchDirs, two)

	a.applyWatchFolders(settings.Settings{WatchDir: one})
	if dirs := watchedDirs(a); len(dirs) != 2 {
		t.Fatalf("watching %v, want the settings folder and the one from the environment", dirs)
	}

	// Taking the environment away leaves the folder the settings still name,
	// rather than tearing the whole intake down.
	os.Unsetenv(envWatchDirs)
	a.applyWatchFolders(settings.Settings{WatchDir: one})
	if dirs := watchedDirs(a); len(dirs) != 1 {
		t.Fatalf("watching %v, want only the folder the settings name", dirs)
	}

	// Clearing the setting stops the watcher outright, which is what the module
	// switch on the features page turns into.
	a.applyWatchFolders(settings.Settings{})
	if dirs := watchedDirs(a); len(dirs) != 0 {
		t.Fatalf("watching %v after the folder was cleared, want nothing", dirs)
	}
}

// The same directory reaching the watcher twice would stage one dropped file
// twice.
func TestOneDirectoryNamedTwiceIsListedOnce(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(envWatchDirs, dir+string(filepath.Separator))

	folders := watchFolders(settings.Settings{WatchDir: dir})
	if len(folders) != 2 {
		// The reader keeps both spellings: telling them apart is the watcher's
		// job, and it does it on the resolved path.
		t.Fatalf("watchFolders = %v, want both spellings handed on", folders)
	}
	a := newCrawlApp(t, false)
	a.applyWatchFolders(settings.Settings{WatchDir: dir})
	if dirs := watchedDirs(a); len(dirs) != 1 {
		t.Fatalf("watching %v, want the two spellings of one directory collapsed", dirs)
	}
}

func watchedDirs(a *App) []string {
	w := a.watcher.Load()
	if w == nil {
		return nil
	}
	return w.Dirs()
}

func TestAPickedFolderLiesApartFromTheWatchedOnes(t *testing.T) {
	a, one, two := newCrawlApp(t, false), t.TempDir(), t.TempDir()
	t.Setenv(envWatchDirs, two)
	s := a.Settings.Get()
	s.WatchDir = one
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	putTask(t, a, collectedTask("1", func(*core.Task) {}))
	for _, folder := range []string{one, filepath.Join(one, "films"), filepath.Join(two, "films")} {
		for use, pick := range map[string]func() error{
			"downloading":         func() error { return a.SetTaskOptions([]string{"1"}, TaskOptions{Dir: &folder}) },
			"unpacking":           func() error { return a.SetTaskOptions([]string{"1"}, TaskOptions{ExtractDir: &folder}) },
			"a client's download": func() error { _, err := a.GrabFolder("", folder, "Film"); return err },
			"a client's category": func() error { _, err := a.ClientCategory("films", folder); return err },
		} {
			var p *settings.PathProblem
			if err := pick(); !errors.As(err, &p) || p.Code != "watchOverlap" {
				t.Errorf("%s into %s: %v, want a watchOverlap", use, folder, err)
			}
		}
	}
	apart := t.TempDir()
	if err := a.SetTaskOptions([]string{"1"}, TaskOptions{Dir: &apart, ExtractDir: &apart}); err != nil {
		t.Errorf("a folder apart from both was refused: %v", err)
	}
	if got := liveTask(a, "1"); got.Dir != apart || got.ExtractDir != apart {
		t.Errorf("the folders are %q and %q, want %q", got.Dir, got.ExtractDir, apart)
	}
}

// A folder saved before it was watched must not cost anybody a download.
func TestAFolderStoredEarlierStillTakesItsDownloads(t *testing.T) {
	watched := t.TempDir()
	films, clips, shows := filepath.Join(watched, "films"), filepath.Join(watched, "clips"), filepath.Join(watched, "shows")
	a, _ := newRuleApp(t, func(s *settings.Settings, _ string) {
		s.WatchDir = watched
		s.Categories = []settings.Category{{ID: "tv", Name: "TV", Dir: shows}}
		s.Packagizer.Rules = []rules.Rule{{
			Conditions: []rules.Condition{{Field: rules.FieldFilename, Op: rules.OpContains, Value: "film"}},
			Action:     rules.Action{DownloadDir: films},
		}}
	})
	a.SetHalted(true)
	a.AddLinks([]string{"https://host.example/film.bin"}, "")
	a.stageFeedJob(feed.Job{URL: "https://host.example/clip.bin", Package: "Clips", Source: feedSource, Dir: clips})
	grab, err := a.GrabFolder("tv", "", "Show")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.AddLinksWithOptions([]string{"https://host.example/show.bin"}, "Show", OriginPaste, LinkBatchOptions{Category: "tv", Dir: grab}); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, x := range a.Tasks() {
		got[filepath.Base(x.URL)] = x.Dir
	}
	want := map[string]string{"film.bin": films, "clip.bin": clips, "show.bin": filepath.Join(shows, "Show")}
	if !maps.Equal(got, want) {
		t.Errorf("the downloads go to %v, want %v", got, want)
	}
	listed := map[string]bool{}
	for _, o := range a.WatchOverlaps() {
		listed[o.Dir] = true
	}
	if !listed[films] || !listed[shows] {
		t.Errorf("listed overlaps %v, want the rule's folder and the category's", listed)
	}
}

func TestADroppedJobForAWatchedFolderKeepsItsOtherOptions(t *testing.T) {
	a, watched := newCrawlApp(t, false), t.TempDir()
	t.Setenv(envWatchDirs, watched)
	a.stageWatchJob(watch.Job{URLs: []string{"https://host.example/one.bin"}, Dir: filepath.Join(watched, "films"), Comment: "for later"})
	tasks := a.Tasks()
	if len(tasks) != 1 || tasks[0].Dir != "" || tasks[0].Comment != "for later" {
		t.Errorf("staged %+v, want one link with its comment and the usual folder", tasks)
	}
}

func TestAFolderFromTheEnvironmentAmongTheDownloadsIsListed(t *testing.T) {
	a, downloads := newCrawlApp(t, false), t.TempDir()
	t.Setenv(envWatchDirs, downloads)
	a.applyWatchFolders(settings.Settings{DownloadDir: downloads})
	if got := a.WatchOverlaps(); len(got) != 1 || got[0].Watch != downloads {
		t.Errorf("overlaps = %+v, want %s", got, downloads)
	}
	a.applyWatchFolders(settings.Settings{DownloadDir: t.TempDir()})
	if got := a.WatchOverlaps(); len(got) != 0 {
		t.Errorf("overlaps = %+v after the download folder moved away", got)
	}
}
