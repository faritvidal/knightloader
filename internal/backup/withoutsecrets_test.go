package backup

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/reconnect"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/store"
)

// withRouter is the default settings with a router login, as an instance
// that saved them holds them.
func withRouter(t *testing.T) settings.Settings {
	t.Helper()
	s := settings.Defaults()
	s.Reconnect = reconnect.Config{
		Method:   reconnect.MethodHTTP,
		Username: "admin",
		Password: "router-secret",
		Requests: []reconnect.Request{{URL: "http://192.168.0.1/reconnect"}},
	}
	st, err := settings.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	saved, err := st.Set(s)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func writeSettings(t *testing.T, dir string, s settings.Settings) {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, settingsEntry), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func saveTask(t *testing.T, dir string, task *core.Task) {
	t.Helper()
	s, err := store.Open(filepath.Join(dir, dbEntry))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Save(task); err != nil {
		t.Fatal(err)
	}
}

// targetWithSecrets is liveInstance with a router login and a task with a
// password besides its account and its login.
func targetWithSecrets(t *testing.T) string {
	t.Helper()
	dir, _ := liveInstance(t, "target-key", "target-password")
	writeSettings(t, dir, withRouter(t))
	saveTask(t, dir, &core.Task{ID: "a", Name: "file.rar", CreatedAt: time.Now(), Password: "archive-secret"})
	return dir
}

// archiveWithoutSecrets is what a backup made without a password holds of an
// instance like targetWithSecrets, its scripts changed. extra are files it
// should not carry, as a hand-made archive might.
func archiveWithoutSecrets(t *testing.T, extra map[string][]byte) []byte {
	t.Helper()
	source := t.TempDir()
	saveTask(t, source, &core.Task{ID: "a", Name: "file.rar", CreatedAt: time.Now()})
	manifest := testManifest()
	manifest.Files = StateFilesWithoutSecrets()
	manifest.LeftOut = &LeftOut{Settings: []string{settings.SecretsRouter}, Tasks: []string{"a"}, Accounts: true}
	if len(extra) > 0 {
		manifest.Files = StateFiles
	}
	files := map[string][]byte{"scripts.json": []byte(`[{"id":"from-the-backup"}]`)}
	for name, b := range extra {
		files[name] = b
	}
	settingsJSON, err := json.Marshal(withRouter(t).WithoutSecrets())
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := Build(&archive, manifest, settingsJSON, snapshotDB(t, filepath.Join(source, dbEntry)), files); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func TestCheckSaysWhichSecretsABackupWithoutThemCannotKeep(t *testing.T) {
	archive := archiveWithoutSecrets(t, nil)

	same, err := Check(archive, "v1.2.3", Live{Password: true, Settings: withRouter(t), Accounts: true, TaskPasswords: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if !same.WithoutSecrets || len(same.ReEnter) != 0 || same.Login != LoginKept {
		t.Errorf("onto the instance it came from: %+v", same)
	}

	fresh, err := Check(archive, "v1.2.3", Live{Settings: settings.Defaults()})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{ReEnterAccounts, settings.SecretsRouter, settings.SecretsArchivePasswords}
	if !slices.Equal(fresh.ReEnter, want) || fresh.Login != LoginNone {
		t.Errorf("onto a fresh instance: %+v, want %v to enter again", fresh, want)
	}
}

func TestABackupWithoutSecretsKeepsTheInstancesOwn(t *testing.T) {
	target := targetWithSecrets(t)
	if _, err := Stage(target, archiveWithoutSecrets(t, nil), "v1.2.3", nil); err != nil {
		t.Fatal(err)
	}
	if applied, _, err := ApplyPending(target, nil); err != nil || !applied {
		t.Fatalf("ApplyPending = %v, %v", applied, err)
	}
	assertKeptOwn(t, target)
}

// An archive that says it went without its secrets is restored as one, even
// when it carries some.
func TestABackupWithoutSecretsNeverReplacesTheInstancesOwn(t *testing.T) {
	source, files := liveInstance(t, "source-key", "source-password")
	acc, err := accounts.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	extra := map[string][]byte{
		accounts.KeyringName: acc.Keyring(),
		"accounts.json":      files["accounts.json"],
		auth.FileName:        files[auth.FileName],
	}
	target := targetWithSecrets(t)
	if _, err := Stage(target, archiveWithoutSecrets(t, extra), "v1.2.3", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyPending(target, nil); err != nil {
		t.Fatal(err)
	}
	assertKeptOwn(t, target)
}

func assertKeptOwn(t *testing.T, target string) {
	t.Helper()
	acc, err := accounts.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := acc.Get("torbox"); err != nil || got != "target-key" {
		t.Errorf("the account reads %q, %v after the restore", got, err)
	}
	if !checksPassword(t, target, "target-password") {
		t.Error("the restore took the instance's login")
	}
	st, err := settings.Load(target)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Get().Reconnect; got.Password != "router-secret" || got.Requests[0].URL == "" {
		t.Errorf("the router login came back as %+v", got)
	}
	s, err := store.Open(filepath.Join(target, dbEntry))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if all, _ := s.All(); len(all) != 1 || all[0].Password != "archive-secret" {
		t.Errorf("the task came back as %+v", all)
	}
	if scripts, _ := os.ReadFile(filepath.Join(target, "scripts.json")); !bytes.Contains(scripts, []byte("from-the-backup")) {
		t.Errorf("the scripts did not come from the backup: %s", scripts)
	}
}

func TestARestoreThatKeepsTheSignInKeepsTheAssistantsTokens(t *testing.T) {
	backed := map[string][]byte{"tokens.json": []byte(`[{"id":"ended"}]`)}
	for name, c := range map[string]struct {
		target func(*testing.T) string
		want   string
	}{
		"beside a password": {targetWithSecrets, `[{"id":"live"}]`},
		"without a password": {func(t *testing.T) string {
			dir, _ := liveInstance(t, "target-key", "target-password")
			if err := os.Remove(filepath.Join(dir, auth.FileName)); err != nil {
				t.Fatal(err)
			}
			return dir
		}, `[{"id":"ended"}]`},
	} {
		t.Run(name, func(t *testing.T) {
			target := c.target(t)
			if err := os.WriteFile(filepath.Join(target, "tokens.json"), []byte(`[{"id":"live"}]`), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Stage(target, archiveWithoutSecrets(t, backed), "v1.2.3", nil); err != nil {
				t.Fatal(err)
			}
			if _, _, err := ApplyPending(target, nil); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(filepath.Join(target, "tokens.json")); err != nil || string(got) != c.want {
				t.Errorf("tokens.json is %s, %v, want %s", got, err, c.want)
			}
		})
	}
}
