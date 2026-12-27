package app

import (
	"log"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/rules"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// packagizeLate asks the Packagizer about a task again once its name or size
// is known. Most hosters say neither while a link is staged, so a rule on the
// file name, type or size finds nothing to go by there.
//
// A rule that matched at staging has had its say, and what the user chose
// since stands.
func (a *App) packagizeLate(id string) {
	pkg, _ := a.matchers()
	if pkg == nil || pkg.Empty() {
		return
	}
	a.mu.Lock()
	t := a.tasks[id]
	if t == nil || t.Status == core.StatusDone {
		a.mu.Unlock()
		return
	}
	cand, had := candidateOf(t), slices.Clone(t.MatchedRules)
	if cand.Package == "" {
		cand.PackageGuess = derivePackage([]*core.Task{t}, "")
	}
	a.mu.Unlock()

	e, before := pkg.Later(cand, had)
	if len(e.Matched) == 0 {
		return
	}
	cfg := a.Settings.Get()
	a.mu.Lock()
	if t = a.tasks[id]; t == nil {
		a.mu.Unlock()
		return
	}
	var copies []taskCopy
	var stop []string
	for _, row := range a.rowsOfLocked(t) {
		a.applyLateLocked(row, e, before, cfg)
		if !row.Enabled && a.active[row.ID] {
			stop = append(stop, row.ID)
		}
		copies = append(copies, a.copyLocked(row))
	}
	a.mu.Unlock()
	a.publishTasks(copies)
	for _, id := range stop {
		log.Printf("task %s: a rule switched the link off once its name was known", id)
		// Not on this goroutine, which may be the backend's own.
		a.spawn(func() { a.StopBack(id) })
	}
}

// applyLateLocked writes e onto t. A field that already holds something is
// replaced only where before says a rule put it there. Caller holds a.mu.
func (a *App) applyLateLocked(t *core.Task, e, before rules.Effect, cfg settings.Settings) {
	// Where a file already lies, moving the task elsewhere would lose it.
	if !a.active[t.ID] && t.File == "" && len(t.WorkFiles) == 0 && t.Loaded == 0 {
		if e.Package != "" && !t.ManualPackage && (t.Origin != OriginJDownloader || t.Package == "") {
			t.Package = e.Package
		}
		if e.Dir != "" && (t.Dir == "" || before.Dir != "") {
			t.Dir = e.Dir
		}
		if e.Category != "" && (t.Category == "" || before.Category != "") {
			t.Category = e.Category
			if p, ok := cfg.PriorityFor(t.Category); ok && t.Priority == 0 && e.Priority == nil {
				t.Priority = p
			}
		}
	}
	if e.ExtractDir != "" && (t.ExtractDir == "" || before.ExtractDir != "") {
		t.ExtractDir = e.ExtractDir
	}
	if e.Comment != "" && (t.Comment == "" || before.Comment != "") {
		t.Comment = e.Comment
	}
	if e.Priority != nil && (t.Priority == 0 || before.Priority != nil) {
		t.Priority = *e.Priority
	}
	if e.Chunks != nil && (t.Chunks == 0 || before.Chunks != nil) {
		t.Chunks = *e.Chunks
	}
	if e.AutoExtract != nil && (t.AutoExtract == nil || before.AutoExtract != nil) {
		v := *e.AutoExtract
		t.AutoExtract = &v
	}
	if e.LinkEnabled != nil && (t.Enabled || before.LinkEnabled != nil) {
		t.Enabled = *e.LinkEnabled
	}
	t.MatchedRules = append(slices.Clone(t.MatchedRules), e.Matched...)
}
