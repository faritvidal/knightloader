package settings

import (
	"bytes"
	"encoding/json"
	"slices"
)

// The groups of secrets in the settings, as a backup made without them names
// them, so a restore can say which sign-ins have to be entered again.
const (
	// SecretsRouter is the reconnect: the router's login, requests and script.
	SecretsRouter = "router"
	// SecretsProxies are the proxy passwords.
	SecretsProxies = "proxies"
	// SecretsTorrent is the qBittorrent password and the cross-seed keys.
	SecretsTorrent = "torrent"
	// SecretsFeeds are the feeds' addresses, which carry an indexer's key.
	SecretsFeeds = "feeds"
	// SecretsNotifications are the notification channels and the old event
	// targets.
	SecretsNotifications = "notifications"
	// SecretsPrograms are the command lines of the idle action and the event
	// programs.
	SecretsPrograms = "programs"
	// SecretsArchivePasswords are the passwords tried on archives.
	SecretsArchivePasswords = "archivePasswords"
)

// WithoutSecrets is s with every value mapSecrets reaches emptied, for a
// backup made without a password. Lists keep their entries, so a restore can
// tell them apart, apart from the archive passwords, which are nothing else.
func (s Settings) WithoutSecrets() Settings {
	out, _ := s.mapSecrets(func(string) (string, error) { return "", nil })
	out.ArchivePasswords = nil
	return out
}

// SecretGroups names the groups that hold a secret in s.
func (s Settings) SecretGroups() []string {
	bare := s.WithoutSecrets()
	var out []string
	for _, g := range []struct {
		name       string
		full, bare any
	}{
		{SecretsRouter, s.Reconnect, bare.Reconnect},
		{SecretsProxies, s.Connections, bare.Connections},
		{SecretsTorrent, s.Torrent.QBittorrent, bare.Torrent.QBittorrent},
		{SecretsTorrent, s.Torrent.CrossSeed, bare.Torrent.CrossSeed},
		{SecretsFeeds, s.Feeds, bare.Feeds},
		{SecretsNotifications, s.NotifyChannels, bare.NotifyChannels},
		{SecretsNotifications, s.EventTargets, bare.EventTargets},
		{SecretsPrograms, s.IdleAction, bare.IdleAction},
		{SecretsPrograms, s.EventPrograms, bare.EventPrograms},
		{SecretsArchivePasswords, s.ArchivePasswords, bare.ArchivePasswords},
	} {
		if !same(g.full, g.bare) && !slices.Contains(out, g.name) {
			out = append(out, g.name)
		}
	}
	return out
}

// KeepSecrets is raw, the settings.json of a backup made without its secrets,
// with the secrets of live put back where live has the same entry: the
// router, a proxy, a channel or a program that is, without its secrets, the
// same in both. An entry the backup changed keeps its blanks, since a secret
// would otherwise go to a host or a program it was never set for. It also
// returns the groups with an entry live had nothing for.
//
// raw is migrated as a load would, since the result is written in this
// build's shape, where a later load does not see the keys an older one held.
func KeepSecrets(raw []byte, live Settings) ([]byte, []string, error) {
	n := Defaults()
	if err := json.Unmarshal(raw, &n); err != nil {
		return nil, nil, err
	}
	n = migrate(raw, n)
	n, _ = migrateEventTargets(raw, n)
	n, missing := n.keepSecrets(live)
	out, err := json.MarshalIndent(n, "", "  ")
	return out, missing, err
}

func (s Settings) keepSecrets(live Settings) (Settings, []string) {
	bare, liveBare := s.WithoutSecrets(), live.WithoutSecrets()
	var missing []string
	note := func(group string, kept bool) {
		if !kept && !slices.Contains(missing, group) {
			missing = append(missing, group)
		}
	}
	var kept bool
	s.Reconnect, kept = keepOne(s.Reconnect, bare.Reconnect, live.Reconnect, liveBare.Reconnect)
	note(SecretsRouter, kept)
	s.Connections, kept = keepEach(s.Connections, bare.Connections, live.Connections, liveBare.Connections)
	note(SecretsProxies, kept)

	t, lt := &s.Torrent, live.Torrent
	t.QBittorrent, kept = keepOne(t.QBittorrent, bare.Torrent.QBittorrent, lt.QBittorrent, liveBare.Torrent.QBittorrent)
	note(SecretsTorrent, kept)
	c, bc, lc, lbc := &t.CrossSeed, bare.Torrent.CrossSeed, lt.CrossSeed, liveBare.Torrent.CrossSeed
	c.RED, kept = keepOne(c.RED, bc.RED, lc.RED, lbc.RED)
	note(SecretsTorrent, kept)
	c.OPS, kept = keepOne(c.OPS, bc.OPS, lc.OPS, lbc.OPS)
	note(SecretsTorrent, kept)
	c.Daemon, kept = keepOne(c.Daemon, bc.Daemon, lc.Daemon, lbc.Daemon)
	note(SecretsTorrent, kept)
	c.Indexers, kept = keepEach(c.Indexers, bc.Indexers, lc.Indexers, lbc.Indexers)
	note(SecretsTorrent, kept)

	s.Feeds, kept = keepEach(s.Feeds, bare.Feeds, live.Feeds, liveBare.Feeds)
	note(SecretsFeeds, kept)
	s.NotifyChannels, kept = keepEach(s.NotifyChannels, bare.NotifyChannels, live.NotifyChannels, liveBare.NotifyChannels)
	note(SecretsNotifications, kept)
	s.EventTargets, kept = keepEach(s.EventTargets, bare.EventTargets, live.EventTargets, liveBare.EventTargets)
	note(SecretsNotifications, kept)
	s.IdleAction, kept = keepOne(s.IdleAction, bare.IdleAction, live.IdleAction, liveBare.IdleAction)
	note(SecretsPrograms, kept)
	s.EventPrograms, kept = keepEach(s.EventPrograms, bare.EventPrograms, live.EventPrograms, liveBare.EventPrograms)
	note(SecretsPrograms, kept)

	if len(s.ArchivePasswords) == 0 {
		s.ArchivePasswords = slices.Clone(live.ArchivePasswords)
		note(SecretsArchivePasswords, len(live.ArchivePasswords) > 0)
	}
	return s, missing
}

// keepOne is got with live's secrets when both are the same without them. An
// entry that brings secrets of its own keeps them. kept is false when got is
// left without secrets, live having none for it either.
func keepOne[T any](got, bare, live, liveBare T) (T, bool) {
	if !same(got, bare) {
		return got, true
	}
	if same(bare, liveBare) {
		return live, !same(live, liveBare)
	}
	return got, false
}

// keepEach is keepOne for every entry of a list, each matched to an entry of
// live not taken yet, so the order of the list does not matter.
func keepEach[T any](got, bare, live, liveBare []T) ([]T, bool) {
	out := slices.Clone(got)
	taken := make([]bool, len(live))
	all := true
	for i := range got {
		if !same(got[i], bare[i]) {
			continue
		}
		j := -1
		for k := range liveBare {
			if !taken[k] && same(liveBare[k], bare[i]) {
				j = k
				break
			}
		}
		if j < 0 {
			all = false
			continue
		}
		taken[j] = true
		out[i] = live[j]
		if same(live[j], liveBare[j]) {
			all = false
		}
	}
	return out, all
}

// same reports whether a and b encode to the same JSON, which is how the
// settings compare as they are stored.
func same(a, b any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}
