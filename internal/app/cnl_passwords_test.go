package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Any page can post to the Click'n'Load listener, so a submission adds only a
// few passwords to the list every archive is tried with, and the list stops
// growing that way at a bound.
func TestAClickNLoadSubmissionAddsBoundedPasswords(t *testing.T) {
	a := newCrawlApp(t, false)
	junk := func(prefix string) []string {
		out := make([]string, 5000)
		for i := range out {
			out[i] = fmt.Sprintf("%s-%d", prefix, i)
		}
		return out
	}
	for i := range 40 {
		a.AddLinksCnL([]string{fmt.Sprintf("https://x.example/%d", i)}, "", junk(fmt.Sprint(i)), "")
	}
	if n := len(a.Settings.Get().ArchivePasswords); n > maxArchivePasswords {
		t.Errorf("Click'n'Load posts grew the archive passwords to %d", n)
	}
}

func TestAClickNLoadSubmissionStillRemembersItsFewPasswords(t *testing.T) {
	a := newCrawlApp(t, false)
	a.AddLinksCnL([]string{"https://x.example/a.rar"}, "", []string{"first", "second", strings.Repeat("x", 4096)}, "")
	got := a.Settings.Get().ArchivePasswords
	if !slices.Contains(got, "first") || !slices.Contains(got, "second") {
		t.Errorf("the archive passwords are %v, want both of the submission's", got)
	}
	if slices.ContainsFunc(got, func(p string) bool { return len(p) > maxSubmittedPasswordLen }) {
		t.Error("an overlong submitted password went into the list")
	}
}

// Remembering passwords merges into what is stored at that moment, so a
// settings change saved meanwhile survives.
func TestRememberingPasswordsKeepsAConcurrentSettingsChange(t *testing.T) {
	a := newCrawlApp(t, false)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			a.rememberPasswords([]string{fmt.Sprintf("pw-%d", i)}, false)
		}()
		go func() {
			defer wg.Done()
			raw, _ := json.Marshal(int64(1000 + i))
			if _, err := a.Settings.SetPartial(map[string]json.RawMessage{"speedLimit": raw}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	cfg := a.Settings.Get()
	for i := range 20 {
		if !slices.Contains(cfg.ArchivePasswords, fmt.Sprintf("pw-%d", i)) {
			t.Errorf("pw-%d was lost to a concurrent save: %v", i, cfg.ArchivePasswords)
		}
	}
	if cfg.SpeedLimit == 0 {
		t.Error("remembering passwords reverted the speed limit")
	}
}

func TestAnOverlongSubmittedPasswordStaysOffTheLinks(t *testing.T) {
	a := newCrawlApp(t, false)
	long := strings.Repeat("x", maxSubmittedPasswordLen+1)
	a.AddLinksCnL([]string{"https://x.example/a.rar"}, "", []string{long, "short"}, "")
	for _, task := range a.Tasks() {
		if task.Password != "short" {
			t.Errorf("%s carries a password of %d bytes, want the short one", task.URL, len(task.Password))
		}
	}
	if len(a.Tasks()) == 0 {
		t.Fatal("no link was added")
	}
	made := a.AddLinksWithPasswords([]string{"https://y.example/b.rar"}, "", []string{long}, "", nil)
	if len(made) != 1 || made[0].Password != long {
		t.Error("a password typed in was cut")
	}
}
