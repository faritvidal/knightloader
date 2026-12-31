package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/notify"

	"github.com/junkerderprovinz/knightloader/internal/feed"
	"github.com/junkerderprovinz/knightloader/internal/schedule"
	"github.com/junkerderprovinz/knightloader/internal/script"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// restarted runs prepare against a fresh install, then starts the app on the
// same data folder again.
func restarted(t *testing.T, prepare func(*App)) *App {
	t.Helper()
	dir := t.TempDir()
	first, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	prepare(first)
	first.Close()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a
}

func webhookChannel(name string) notify.Channel {
	return notify.Channel{
		ID: name, Name: name, Kind: notify.KindWebhook, Enabled: true,
		Webhook: &notify.Webhook{URL: "https://" + name + ".example/hook"},
	}
}

func TestScriptsSwitchedOffAsAWholeComeBackSwitchedOffOneByOne(t *testing.T) {
	a := restarted(t, func(a *App) {
		for name, enabled := range map[string]bool{"one": true, "two": false} {
			if _, err := a.Scripts.SaveScript(script.Script{
				Name: name, Trigger: script.TriggerTaskDone, Code: "notify('ran');", Enabled: enabled,
			}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := a.ApplySettings(settings.Settings{ModulesOff: []string{"torrents", "scripting"}}); err != nil {
			t.Fatal(err)
		}
	})

	list := a.Scripts.ListScripts()
	if len(list) != 2 {
		t.Fatalf("%d scripts are left, want 2", len(list))
	}
	for _, sc := range list {
		if sc.Enabled || sc.Code == "" {
			t.Errorf("script %q came back as %+v, want it whole and switched off", sc.Name, sc)
		}
	}
	if s := a.Settings.Get(); s.ModuleOff("scripting") || !s.ModuleOff("torrents") {
		t.Errorf("ModulesOff = %q, want only torrents", s.ModulesOff)
	}
}

func TestParkedEventTargetsComeBackSwitchedOff(t *testing.T) {
	channels, err := json.Marshal([]notify.Channel{webhookChannel("door"), webhookChannel("phone")})
	if err != nil {
		t.Fatal(err)
	}
	for name, parked := range map[string]string{
		"channels":      string(channels),
		"event targets": `[{"id":"1","name":"door","enabled":true,"url":"https://door.example/hook","triggers":["task.done"]},{"id":"2","name":"phone","enabled":true,"url":"https://phone.example/hook","triggers":["task.done"]}]`,
	} {
		t.Run(name, func(t *testing.T) {
			a := restarted(t, func(a *App) {
				if err := a.SetParked(`{"watch":"/srv/watch","eventtargets":` + parked + `}`); err != nil {
					t.Fatal(err)
				}
			})
			got := a.Settings.Get().NotifyChannels
			if len(got) != 2 {
				t.Fatalf("%d event targets came back, want 2: %+v", len(got), got)
			}
			for i, want := range []string{"door", "phone"} {
				if got[i].Name != want || got[i].Enabled {
					t.Errorf("target %d came back as %+v, want %q switched off", i, got[i], want)
				}
			}
			if left, err := a.Parked(); err != nil || left != `{"watch":"/srv/watch"}` {
				t.Errorf("parked values = %s (%v), want only the watch folder", left, err)
			}
		})
	}
}

func TestParkedSubscriptionsAndSchedulesComeBackSwitchedOff(t *testing.T) {
	a := restarted(t, func(a *App) {
		if err := a.SetParked(`{"watch":"/srv/watch",
			"feeds":[{"url":"https://192.0.2.11/a.xml","intervalMinutes":30},{"url":"https://192.0.2.12/b.xml"}],
			"scheduler":[{"name":"night","days":[1,2],"start":"22:00","end":"06:00","action":"pause"}]}`); err != nil {
			t.Fatal(err)
		}
	})
	s := a.Settings.Get()
	if len(s.Feeds) != 2 || !s.Feeds[0].Disabled || !s.Feeds[1].Disabled || s.Feeds[0].IntervalMinutes != 30 {
		t.Errorf("subscriptions = %+v, want both back as they were and switched off", s.Feeds)
	}
	if len(s.Schedule) != 1 || !s.Schedule[0].Disabled || s.Schedule[0].Name != "night" {
		t.Errorf("schedules = %+v, want the one back as it was and switched off", s.Schedule)
	}
	if left, err := a.Parked(); err != nil || left != `{"watch":"/srv/watch"}` {
		t.Errorf("parked values = %s (%v), want only the watch folder", left, err)
	}
}

func TestParkedSubscriptionsAndSchedulesNeverReplaceTheOnesInUse(t *testing.T) {
	a := restarted(t, func(a *App) {
		if _, err := a.ApplySettings(settings.Settings{
			Feeds:    []feed.Subscription{{URL: "https://192.0.2.11/current.xml"}},
			Schedule: []schedule.Entry{{Name: "current", Days: []time.Weekday{1}, Start: "22:00", End: "06:00", Action: schedule.ActionPause}},
		}); err != nil {
			t.Fatal(err)
		}
		if err := a.SetParked(`{"feeds":[{"url":"https://192.0.2.12/old.xml"}],
			"scheduler":[{"name":"old","days":[1],"start":"22:00","end":"06:00","action":"pause"}]}`); err != nil {
			t.Fatal(err)
		}
	})
	s := a.Settings.Get()
	if len(s.Feeds) != 1 || s.Feeds[0].URL != "https://192.0.2.11/current.xml" || s.Feeds[0].Disabled {
		t.Errorf("subscriptions = %+v, want the current one untouched", s.Feeds)
	}
	if len(s.Schedule) != 1 || s.Schedule[0].Name != "current" || s.Schedule[0].Disabled {
		t.Errorf("schedules = %+v, want the current one untouched", s.Schedule)
	}
}

func TestParkedEventTargetsNeverReplaceTheOnesInUse(t *testing.T) {
	a := restarted(t, func(a *App) {
		if _, err := a.ApplySettings(settings.Settings{NotifyChannels: []notify.Channel{webhookChannel("current")}}); err != nil {
			t.Fatal(err)
		}
		old, err := json.Marshal(map[string]any{"eventtargets": []notify.Channel{webhookChannel("old")}})
		if err != nil {
			t.Fatal(err)
		}
		if err := a.SetParked(string(old)); err != nil {
			t.Fatal(err)
		}
	})
	if got := a.Settings.Get().NotifyChannels; len(got) != 1 || got[0].Name != "current" || !got[0].Enabled {
		t.Errorf("event targets = %+v, want the current one untouched", got)
	}
}
