package settings

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// WatchOverlap is a watched folder and a folder downloads are written to where
// one lies in the other. A job file that arrives as a download would be carried
// out there like one the owner dropped.
type WatchOverlap struct {
	Watch string `json:"watch"`
	Dir   string `json:"dir"`
	// field is the setting Dir comes from.
	field string
}

// WatchOverlaps lists the overlaps of the folders in watched with the download,
// working and category folders of s. dataDir holds the download folder used
// while none is set.
func WatchOverlaps(dataDir string, s Settings, watched ...string) []WatchOverlap {
	downloads := s.DownloadDir
	if strings.TrimSpace(downloads) == "" {
		downloads = filepath.Join(dataDir, DownloadsDirName)
	}
	written := []WatchOverlap{{Dir: downloads, field: "downloadDir"}, {Dir: s.WorkDir, field: "workDir"}}
	for i, c := range s.Categories {
		written = append(written, WatchOverlap{Dir: c.Dir, field: fmt.Sprintf("categories.%d", i)})
	}
	var out []WatchOverlap
	for _, watch := range watched {
		watch = strings.TrimSpace(watch)
		for _, w := range written {
			w.Watch, w.Dir = watch, strings.TrimSpace(w.Dir)
			if watch != "" && w.Dir != "" && (HoldsData(watch, w.Dir) || HoldsData(fixedPrefix(w.Dir), watch)) {
				out = append(out, w)
			}
		}
	}
	return out
}

// CheckWatchFolder returns a *PathProblem for the first overlap of the watch
// folder that s has and stored has not. What was saved earlier stays usable, so
// it does not refuse a change elsewhere.
func CheckWatchFolder(dataDir string, stored, s Settings) error {
	had := WatchOverlaps(dataDir, stored, stored.WatchDir)
	for _, o := range WatchOverlaps(dataDir, s, s.WatchDir) {
		if slices.ContainsFunc(had, func(h WatchOverlap) bool { return h.Watch == o.Watch && h.Dir == o.Dir }) {
			continue
		}
		field := o.field
		if strings.TrimSpace(s.WatchDir) != strings.TrimSpace(stored.WatchDir) {
			field = "watchDir"
		}
		return &PathProblem{Field: field, What: "the watch folder", Code: "watchOverlap", Dir: o.Dir, Watch: o.Watch}
	}
	return nil
}
