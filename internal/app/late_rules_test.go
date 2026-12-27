package app

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/rules"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

func off() *bool { v := false; return &v }

func ofType(name, exts string, act rules.Action) rules.Rule {
	return rules.Rule{
		Name:       name,
		Conditions: []rules.Condition{{Field: rules.FieldFiletype, Op: rules.OpMatches, Value: "(?i)^(?:" + exts + ")$"}},
		Action:     act,
	}
}

// addNamedLater stages links native.example names only when it is asked about
// them, and returns them once it has been.
func addNamedLater(t *testing.T, a *App, names map[string]resolver.LinkInfo) map[string]core.Task {
	t.Helper()
	isolateResolvers(a, &nativeClient{infos: names})
	links := make([]string, 0, len(names))
	for u := range names {
		links = append(links, u)
	}
	a.AddLinks(links, "")
	out := map[string]core.Task{}
	waitFor(t, "the hoster to say what is behind the links", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		clear(out)
		for _, task := range a.tasks {
			if task.Online == core.AvailOnline {
				out[task.URL] = *task
			}
		}
		return len(out) == len(names)
	})
	return out
}

func TestARuleOnTheFileTypeDisablesALinkNamedLater(t *testing.T) {
	a, _ := newRuleApp(t, func(s *settings.Settings, _ string) {
		s.Packagizer = rules.Set{Rules: []rules.Rule{ofType("no recovery volumes", "rev", rules.Action{LinkEnabled: off()})}}
	})
	const rev, rar = "https://native.example/f/aaa", "https://native.example/f/bbb"
	got := addNamedLater(t, a, map[string]resolver.LinkInfo{
		rev: {Availability: core.AvailOnline, Name: "Show.part1.rev", Size: 100},
		rar: {Availability: core.AvailOnline, Name: "Show.part1.rar", Size: 100},
	})
	if got[rev].Enabled {
		t.Error("the .rev link is still enabled")
	}
	if m := got[rev].MatchedRules; len(m) != 1 || m[0] != "no recovery volumes" {
		t.Errorf("matched rules = %v, want the rule that disabled it", m)
	}
	if !got[rar].Enabled {
		t.Error("the .rar link was disabled as well")
	}
}

func TestARuleOnTheSizeFitsOnceTheSizeIsKnown(t *testing.T) {
	a, _ := newRuleApp(t, func(s *settings.Settings, _ string) {
		s.Packagizer = rules.Set{Rules: []rules.Rule{{
			Name:       "small",
			Conditions: []rules.Condition{{Field: rules.FieldFilesize, Op: rules.OpBetween, Max: 1000}},
			Action:     rules.Action{Comment: "small one"},
		}}}
	})
	a.Probe = probeFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, ContentLength: 500, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
	})
	created := a.AddLinks([]string{"https://host.example/readme.txt"}, "")
	if len(created) != 1 {
		t.Fatalf("staged %d links", len(created))
	}
	waitFor(t, "the size", func() bool { return liveTask(a, created[0].ID).Size == 500 })
	waitFor(t, "the rule on the size", func() bool { return liveTask(a, created[0].ID).Comment == "small one" })
}

func TestALateRuleLeavesTheRulesBeforeItAlone(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, base string) {
		s.Packagizer = rules.Set{Rules: []rules.Rule{
			{
				Name:       "everything",
				Conditions: []rules.Condition{{Field: rules.FieldHoster, Op: rules.OpEquals, Value: "native.example"}},
				Action:     rules.Action{PackageName: "Batch", Comment: "from the hoster", DownloadDir: base + "/all"},
			},
			ofType("films", "mkv", rules.Action{DownloadDir: base + "/films"}),
		}}
	})
	const link = "https://native.example/f/aaa"
	got := addNamedLater(t, a, map[string]resolver.LinkInfo{link: {Availability: core.AvailOnline, Name: "Fox.mkv", Size: 100}})[link]
	if got.Dir != base+"/films" {
		t.Errorf("dir = %q, want the films folder, the later rule", got.Dir)
	}
	if got.Package != "Batch" || got.Comment != "from the hoster" {
		t.Errorf("package %q, comment %q, want both as the first rule set them", got.Package, got.Comment)
	}
	if len(got.MatchedRules) != 2 {
		t.Errorf("matched rules = %v, want both", got.MatchedRules)
	}
}

// Rules had their say when the link was staged, so what the user changed since
// stands.
func TestALateNameKeepsWhatTheUserSet(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, base string) {
		s.Packagizer = rules.Set{Rules: []rules.Rule{
			{
				Name:       "everything",
				Conditions: []rules.Condition{{Field: rules.FieldHoster, Op: rules.OpEquals, Value: "native.example"}},
				Action:     rules.Action{LinkEnabled: off()},
			},
			ofType("films", "mkv", rules.Action{PackageName: "Films", DownloadDir: base + "/films", Comment: "a film"}),
		}}
	})
	const link = "https://native.example/f/aaa"
	id := putTask(t, a, core.Task{
		URL: link, Name: link, Status: core.StatusCollected, Enabled: true, MatchedRules: []string{"everything"},
		Package: "Mine", ManualPackage: true, Dir: base + "/mine", Comment: "mine",
	}).ID
	isolateResolvers(a, &nativeClient{infos: map[string]resolver.LinkInfo{link: {Availability: core.AvailOnline, Name: "Fox.mkv", Size: 100}}})

	a.RecheckTasks([]string{id})

	got := liveTask(a, id)
	if got.Name != "Fox.mkv" {
		t.Fatalf("name = %q, want the hoster's", got.Name)
	}
	if !got.Enabled {
		t.Error("a rule that had its say at staging switched the link off again")
	}
	if got.Package != "Mine" || got.Dir != base+"/mine" || got.Comment != "mine" {
		t.Errorf("package %q, dir %q, comment %q, want the user's own", got.Package, got.Dir, got.Comment)
	}
}

// Most services name a file only when its download starts.
func TestARunningDownloadThatARuleDisablesStops(t *testing.T) {
	a, _ := newRuleApp(t, func(s *settings.Settings, _ string) {
		s.Packagizer = rules.Set{Rules: []rules.Rule{ofType("no recovery volumes", "rev", rules.Action{LinkEnabled: off()})}}
	})
	const link = "https://native.example/f/aaa"
	id := putTask(t, a, core.Task{URL: link, Name: link, Status: core.StatusRunning, Enabled: true}).ID
	a.mu.Lock()
	a.active[id] = true
	a.mu.Unlock()

	a.onUpdate(id, core.Update{Status: core.StatusRunning, Name: "Show.part1.rev", Size: 100})

	waitFor(t, "the download to stop", func() bool { return liveTask(a, id).Status == core.StatusQueued })
	if liveTask(a, id).Enabled {
		t.Error("the link is still enabled")
	}
}
