package settings

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

var everySecretGroup = []string{
	SecretsRouter, SecretsProxies, SecretsTorrent, SecretsFeeds,
	SecretsNotifications, SecretsPrograms, SecretsArchivePasswords,
}

func TestSettingsWithoutSecretsHoldNone(t *testing.T) {
	s := everySecret()
	raw, err := json.Marshal(s.WithoutSecrets())
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range secretsInEverySecret {
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("the settings without secrets hold %q", secret)
		}
	}
	for _, kept := range []string{"proxy.example.invalid", "the cellar box", "Prowlarr 1"} {
		if !bytes.Contains(raw, []byte(kept)) {
			t.Errorf("leaving the secrets out took %q with them", kept)
		}
	}
	if got := s.SecretGroups(); !sameGroups(got, everySecretGroup) {
		t.Errorf("SecretGroups = %v, want %v", got, everySecretGroup)
	}
	if got := Defaults().SecretGroups(); len(got) != 0 {
		t.Errorf("a fresh install holds secrets in %v", got)
	}
}

func sameGroups(a, b []string) bool {
	return reflect.DeepEqual(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// keepSecrets runs KeepSecrets on the settings backup and decodes the result.
func keepSecrets(t *testing.T, backup, live Settings) (Settings, []string) {
	t.Helper()
	raw, err := json.Marshal(backup)
	if err != nil {
		t.Fatal(err)
	}
	out, missing, err := KeepSecrets(raw, live)
	if err != nil {
		t.Fatal(err)
	}
	got := Defaults()
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	return got, missing
}

func TestARestoreKeepsTheInstancesOwnSecrets(t *testing.T) {
	live := everySecret()
	got, missing := keepSecrets(t, live.WithoutSecrets(), live)
	if len(missing) != 0 {
		t.Errorf("%v are missing on the instance the backup was made on", missing)
	}
	for name, pair := range map[string][2]any{
		"reconnect":         {got.Reconnect, live.Reconnect},
		"proxies":           {got.Connections, live.Connections},
		"qBittorrent":       {got.Torrent.QBittorrent, live.Torrent.QBittorrent},
		"cross-seed":        {got.Torrent.CrossSeed, live.Torrent.CrossSeed},
		"feeds":             {got.Feeds, live.Feeds},
		"channels":          {got.NotifyChannels, live.NotifyChannels},
		"idle action":       {got.IdleAction, live.IdleAction},
		"event programs":    {got.EventPrograms, live.EventPrograms},
		"archive passwords": {got.ArchivePasswords, live.ArchivePasswords},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("the %s come back as %+v, want %+v", name, pair[0], pair[1])
		}
	}
}

// A secret is set for one place. An entry the backup changed in any other
// value is another entry, and the secret does not move to it.
func TestASecretDoesNotFollowAChangedEntry(t *testing.T) {
	live := everySecret()
	backup := live.WithoutSecrets()
	backup.Connections[0].Host = "elsewhere.invalid"
	backup.NotifyChannels[0].Name = "another channel"
	backup.Torrent.CrossSeed.Daemon.Folder = "/elsewhere"

	got, missing := keepSecrets(t, backup, live)
	if got.Connections[0].Password != "" {
		t.Error("the proxy password went to another host")
	}
	if got.NotifyChannels[0].Webhook.URL != "" {
		t.Error("the webhook went to another channel")
	}
	if got.Torrent.CrossSeed.Daemon.APIKey != "" {
		t.Error("the daemon key went to another daemon")
	}
	if got.Torrent.CrossSeed.RED != live.Torrent.CrossSeed.RED || got.Reconnect.Password != live.Reconnect.Password {
		t.Error("an entry that did not change lost its secrets")
	}
	if want := []string{SecretsProxies, SecretsNotifications, SecretsTorrent}; !sameGroups(missing, want) {
		t.Errorf("missing = %v, want %v", missing, want)
	}
}

func TestOnAFreshInstanceEverySecretIsToBeEnteredAgain(t *testing.T) {
	got, missing := keepSecrets(t, everySecret().WithoutSecrets(), Defaults())
	if !sameGroups(missing, everySecretGroup) {
		t.Errorf("missing = %v, want %v", missing, everySecretGroup)
	}

	dir := t.TempDir()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := Load(dir)
	if err != nil {
		t.Fatalf("the restored settings do not load: %v", err)
	}
	loaded, _ := json.Marshal(st.Get())
	for _, secret := range secretsInEverySecret {
		if bytes.Contains(loaded, []byte(secret)) {
			t.Errorf("the restored settings hold %q", secret)
		}
	}
	if !bytes.Contains(loaded, []byte("proxy.example.invalid")) {
		t.Error("the proxy without its password is gone")
	}
}

func TestASecretTheInstanceLacksToo(t *testing.T) {
	backed := Defaults()
	backed.Reconnect.Password = "router-password"
	raw, err := json.Marshal(backed.WithoutSecrets())
	if err != nil {
		t.Fatal(err)
	}
	_, missing, err := KeepSecrets(raw, Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(missing, SecretsRouter) {
		t.Errorf("missing = %v, want the router, which the instance has no password for either", missing)
	}
}
