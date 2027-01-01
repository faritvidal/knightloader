package app

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/junkerderprovinz/parleyport/kit/notify"
	"github.com/junkerderprovinz/parleyport/kit/notify/legacy"

	"github.com/junkerderprovinz/knightloader/internal/feed"
	"github.com/junkerderprovinz/knightloader/internal/schedule"
)

// retireAutomationSwitches takes over what the switches of older versions
// turned off: the scripts, the event targets, the subscriptions and the
// schedules, each as a whole. Their entries come back switched off one by one,
// so an update starts nothing its owner had stopped. The event programs get
// the same from the settings package.
func (a *App) retireAutomationSwitches() error {
	s := a.Settings.Get()
	patch := map[string]any{}
	if s.ModuleOff("scripting") {
		for _, sc := range a.Scripts.ListScripts() {
			if !sc.Enabled {
				continue
			}
			sc.Enabled = false
			if _, err := a.Scripts.SaveScript(sc); err != nil {
				return fmt.Errorf("switch off the script %q: %w", sc.Name, err)
			}
		}
		patch["modulesOff"] = slices.DeleteFunc(slices.Clone(s.ModulesOff), func(id string) bool { return id == "scripting" })
	}

	parked, err := a.Parked()
	if err != nil {
		return err
	}
	var doc map[string]json.RawMessage
	_ = json.Unmarshal([]byte(parked), &doc)
	held := len(doc)
	// Entries set up since then replaced the parked ones.
	if channels := parkedChannels(doc["eventtargets"]); len(channels) > 0 && len(s.NotifyChannels) == 0 {
		for i := range channels {
			channels[i].Enabled = false
		}
		patch["notifyChannels"] = channels
	}
	var subs []feed.Subscription
	if json.Unmarshal(doc["feeds"], &subs) == nil && len(subs) > 0 && len(s.Feeds) == 0 {
		for i := range subs {
			subs[i].Disabled = true
		}
		patch["feeds"] = subs
	}
	var windows []schedule.Entry
	if json.Unmarshal(doc["scheduler"], &windows) == nil && len(windows) > 0 && len(s.Schedule) == 0 {
		for i := range windows {
			windows[i].Disabled = true
		}
		patch["schedule"] = windows
	}

	for _, id := range []string{"eventtargets", "feeds", "scheduler"} {
		delete(doc, id)
	}
	if err := a.patchStored(patch); err != nil || len(doc) == held {
		return err
	}
	rest, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return a.SetParked(string(rest))
}

func (a *App) patchStored(patch map[string]any) error {
	if len(patch) == 0 {
		return nil
	}
	raw := make(map[string]json.RawMessage, len(patch))
	for key, v := range patch {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		raw[key] = b
	}
	_, err := a.Settings.SetPartial(raw)
	return err
}

// parkedChannels reads the channels in raw. A list from before the channels
// holds event targets, which come back as channels.
func parkedChannels(raw json.RawMessage) []notify.Channel {
	var rows []map[string]json.RawMessage
	if json.Unmarshal(raw, &rows) != nil {
		return nil
	}
	if slices.ContainsFunc(rows, func(r map[string]json.RawMessage) bool { return r["kind"] == nil }) {
		channels, err := legacy.FromTargets(raw)
		if err != nil {
			return nil
		}
		return channels
	}
	var channels []notify.Channel
	if json.Unmarshal(raw, &channels) != nil {
		return nil
	}
	return channels
}
