package settings

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/feed"
	"github.com/junkerderprovinz/knightloader/internal/rules"
)

func TestAWatchFolderMayNotOverlapAFolderOfDownloads(t *testing.T) {
	root := t.TempDir()
	in := func(names ...string) string { return filepath.Join(append([]string{root}, names...)...) }
	apart := Settings{DownloadDir: in("downloads"), ExtractTo: in("unpacked"), WatchDir: in("watch")}
	for name, c := range map[string]struct {
		change func(*Settings)
		field  string
	}{
		"the download folder itself":      {func(s *Settings) { s.WatchDir = in("downloads") }, "watchDir"},
		"inside the download folder":      {func(s *Settings) { s.WatchDir = in("downloads", "watch") }, "watchDir"},
		"around the download folder":      {func(s *Settings) { s.WatchDir = root }, "watchDir"},
		"a download folder moved onto it": {func(s *Settings) { s.DownloadDir = in("watch", "<date>") }, "downloadDir"},
		"a working folder in it":          {func(s *Settings) { s.WorkDir = in("watch", "tmp") }, "workDir"},
		"a category in it": {func(s *Settings) {
			s.Categories = []Category{{Name: "TV", Dir: in("tv")}, {Name: "Films", Dir: in("watch", "films")}}
		}, "categories.1"},
		"an extraction folder in it":      {func(s *Settings) { s.ExtractTo = in("watch", "<packagename>") }, "extractTo"},
		"an extraction folder around it":  {func(s *Settings) { s.ExtractTo = root }, "extractTo"},
		"a folder unpacked files move to": {func(s *Settings) { s.ExtractMoveTo = in("watch") }, "extractMoveTo"},
		"a category's extraction in it":   {func(s *Settings) { s.Categories = []Category{{Name: "TV", ExtractTo: in("watch", "tv")}} }, "categories.0"},
		"a rule's download folder in it": {func(s *Settings) {
			s.Packagizer.Rules = []rules.Rule{{Name: "one"}, {Action: rules.Action{DownloadDir: in("watch", "<jd:packagename>")}}}
		}, "packagizer.rules.1.action.downloadDir"},
		"a rule's folder for unpacked files": {func(s *Settings) {
			s.Packagizer.Rules = []rules.Rule{{Action: rules.Action{ExtractDir: root}}}
		}, "packagizer.rules.0.action.extractDir"},
		"a subscription's folder in it":    {func(s *Settings) { s.Feeds = []feed.Subscription{{Dir: in("watch")}} }, "feeds.0.dir"},
		"moved into the extraction folder": {func(s *Settings) { s.WatchDir = in("unpacked", "jobs") }, "watchDir"},
	} {
		s := apart
		c.change(&s)
		var p *PathProblem
		if err := CheckWatchFolder(in("data"), apart, s); !errors.As(err, &p) || p.Code != "watchOverlap" || p.Field != c.field {
			t.Errorf("%s: %v, want a watchOverlap at %s", name, err, c.field)
		}
		if err := CheckWatchFolder(in("data"), s, s); err != nil {
			t.Errorf("%s: saved again as it is stored: %v", name, err)
		}
	}
	next := apart
	next.Categories = []Category{{Name: "TV", Dir: in("downloads", "tv")}}
	if err := CheckWatchFolder(in("data"), apart, next); err != nil {
		t.Errorf("folders that lie apart are refused: %v", err)
	}
}

func TestARuleSwitchedOffMayNameAWatchedFolder(t *testing.T) {
	root := t.TempDir()
	apart := Settings{DownloadDir: filepath.Join(root, "downloads"), WatchDir: filepath.Join(root, "watch")}
	rule := rules.Rule{Action: rules.Action{DownloadDir: apart.WatchDir}}
	on, off, listOff := apart, apart, apart
	on.Packagizer.Rules = []rules.Rule{rule}
	listOff.Packagizer = rules.Set{Rules: on.Packagizer.Rules, Disabled: true}
	rule.Disabled = true
	off.Packagizer.Rules = []rules.Rule{rule}
	if err := CheckWatchFolder(root, apart, off); err != nil {
		t.Errorf("a rule switched off was refused: %v", err)
	}
	if err := CheckWatchFolder(root, off, on); err == nil {
		t.Error("the rule was switched on without a word")
	}
	if err := CheckWatchFolder(root, apart, listOff); err == nil {
		t.Error("a list switched off took the rule, which the module switch would bring back")
	}
}

func TestAFolderWithTwoUsesOverlapsOnce(t *testing.T) {
	shared, watch := t.TempDir(), t.TempDir()
	inside := filepath.Join(shared, "watch")
	s := Settings{DownloadDir: shared, ExtractTo: shared, Categories: []Category{{Name: "TV", Dir: shared, ExtractTo: shared}}}
	if got := WatchOverlaps(t.TempDir(), s, inside, watch); len(got) != 1 || got[0].Watch != inside || got[0].Dir != shared {
		t.Errorf("overlaps = %+v, want the one pair of folders", got)
	}
}

func TestTheBuiltInDownloadFolderCountsAsOne(t *testing.T) {
	data := t.TempDir()
	watch := filepath.Join(data, DownloadsDirName)
	if got := WatchOverlaps(data, Settings{}, watch); len(got) != 1 || got[0].Watch != watch {
		t.Errorf("overlaps = %+v, want the built-in download folder", got)
	}
}
