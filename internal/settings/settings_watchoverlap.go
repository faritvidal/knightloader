package settings

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// WatchOverlap is a watched folder and a folder downloads are written or
// unpacked to where one lies in the other. A job file that arrives there would
// be carried out like one the owner dropped.
type WatchOverlap struct {
	Watch string `json:"watch"`
	Dir   string `json:"dir"`
	// field is the setting Dir comes from.
	field string
}

// WatchOverlaps lists the overlaps of the folders in watched with the download,
// working, extraction and category folders of s and those of its subscriptions
// and Packagizer rules, each pair of folders once. A rule switched off does not
// count; one in a list switched off does, since the module switch brings the
// whole list back without a look at it. dataDir holds the download folder used
// while none is set.
func WatchOverlaps(dataDir string, s Settings, watched ...string) []WatchOverlap {
	downloads := s.DownloadDir
	if strings.TrimSpace(downloads) == "" {
		downloads = filepath.Join(dataDir, DownloadsDirName)
	}
	written := []WatchOverlap{
		{Dir: downloads, field: "downloadDir"}, {Dir: s.WorkDir, field: "workDir"},
		{Dir: s.ExtractTo, field: "extractTo"}, {Dir: s.ExtractMoveTo, field: "extractMoveTo"},
	}
	for i, c := range s.Categories {
		field := fmt.Sprintf("categories.%d", i)
		written = append(written, WatchOverlap{Dir: c.Dir, field: field}, WatchOverlap{Dir: c.ExtractTo, field: field})
	}
	for i, f := range s.Feeds {
		written = append(written, WatchOverlap{Dir: f.Dir, field: fmt.Sprintf("feeds.%d.dir", i)})
	}
	for i, r := range s.Packagizer.Rules {
		if r.Disabled {
			continue
		}
		field := fmt.Sprintf("packagizer.rules.%d.action.", i)
		written = append(written, WatchOverlap{Dir: r.Action.DownloadDir, field: field + "downloadDir"},
			WatchOverlap{Dir: r.Action.ExtractDir, field: field + "extractDir"})
	}
	var out []WatchOverlap
	for _, watch := range watched {
		watch = strings.TrimSpace(watch)
		for _, w := range written {
			w.Watch, w.Dir = watch, strings.TrimSpace(w.Dir)
			if overlaps(watch, w.Dir) && !slices.ContainsFunc(out, w.samePair) {
				out = append(out, w)
			}
		}
	}
	return out
}

func overlaps(watch, dir string) bool {
	return watch != "" && dir != "" && (HoldsData(watch, dir) || HoldsData(fixedPrefix(dir), watch))
}

func (o WatchOverlap) samePair(p WatchOverlap) bool { return o.Watch == p.Watch && o.Dir == p.Dir }

func (o WatchOverlap) problem(field string) error {
	return &PathProblem{Field: field, What: "the watch folder", Code: "watchOverlap", Dir: o.Dir, Watch: o.Watch}
}

// CheckApartFromWatched returns a *PathProblem where dir, a folder outside the
// settings such as one package's, overlaps a folder in watched.
func CheckApartFromWatched(dir string, watched ...string) error {
	for _, watch := range watched {
		if overlaps(watch, dir) {
			return WatchOverlap{Watch: watch, Dir: dir}.problem("")
		}
	}
	return nil
}

// CheckWatchFolder returns a *PathProblem for the first overlap that s has and
// stored has not, of the watch folder or of one in also, which is watched
// whatever the settings say. What was saved earlier stays usable, so it does
// not refuse a change elsewhere.
func CheckWatchFolder(dataDir string, stored, s Settings, also ...string) error {
	had := WatchOverlaps(dataDir, stored, append([]string{stored.WatchDir}, also...)...)
	for _, o := range WatchOverlaps(dataDir, s, append([]string{s.WatchDir}, also...)...) {
		if slices.ContainsFunc(had, o.samePair) {
			continue
		}
		field := o.field
		if watch := strings.TrimSpace(s.WatchDir); o.Watch == watch && watch != strings.TrimSpace(stored.WatchDir) {
			field = "watchDir"
		}
		return o.problem(field)
	}
	return nil
}
