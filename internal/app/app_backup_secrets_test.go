package app

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/core"
)

// secretsOfAnInstance are the secrets withSecrets stores that an archive
// holds as they are. The account is sealed with the credential key, which
// comes along in accounts.KeyringName.
var secretsOfAnInstance = []string{"router-password", "archive-password"}

// withSecrets gives a an account, a router password and a task with a
// password.
func withSecrets(t *testing.T, a *App) {
	t.Helper()
	if err := a.Accounts.SetCredential("torbox", "", accounts.Credential{APIKey: "torbox-api-key"}); err != nil {
		t.Fatal(err)
	}
	cfg := a.Settings.Get()
	cfg.Reconnect.Password = "router-password"
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.Save(&core.Task{ID: "t1", Name: "set.rar", Password: "archive-password", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

// holds reports whether any entry of archive holds secret, read past the
// zip's compression.
func holds(t *testing.T, archive []byte, secret string) bool {
	t.Helper()
	for _, f := range zipEntries(t, archive) {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(secret)) {
			return true
		}
	}
	return false
}

func zipEntries(t *testing.T, archive []byte) []*zip.File {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	return zr.File
}

// carriesAccounts reports whether archive carries the credential store.
func carriesAccounts(t *testing.T, archive []byte) bool {
	t.Helper()
	return slices.ContainsFunc(zipEntries(t, archive), func(f *zip.File) bool {
		return f.Name == accounts.KeyringName || f.Name == "accounts.json"
	})
}

func newestBackup(t *testing.T, st AutoBackupState) []byte {
	t.Helper()
	if len(st.Files) == 0 {
		t.Fatalf("no automatic backup was written: %+v", st.Last)
	}
	raw, err := os.ReadFile(filepath.Join(st.Dir, st.Files[0].Name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestWithoutABackupPasswordTheAutomaticBackupLeavesTheSecretsOut(t *testing.T) {
	t.Parallel()
	for name, key := range map[string]bool{"without an app key": false, "with an app key": true} {
		t.Run(name, func(t *testing.T) {
			a := backupApp(t, t.TempDir(), 1, 7)
			if key {
				a.AppKey = newKey(t)
			}
			withSecrets(t, a)

			st := sweepBackup(t, a)
			if st.Locked || !strings.HasSuffix(st.Files[0].Name, "-without-passwords.zip") {
				t.Fatalf("the backup is %v, locked %v", fileNames(st.Files), st.Locked)
			}
			raw := newestBackup(t, st)
			for _, secret := range secretsOfAnInstance {
				if holds(t, raw, secret) {
					t.Errorf("the backup holds %q", secret)
				}
			}
			if carriesAccounts(t, raw) {
				t.Error("the backup carries the stored accounts")
			}
			if _, err := backup.Stage(t.TempDir(), raw, buildinfo.Version, nil); err != nil {
				t.Errorf("a restore refuses the backup: %v", err)
			}
		})
	}
}

func TestWithABackupPasswordTheAutomaticBackupIsLocked(t *testing.T) {
	t.Parallel()
	a := backupApp(t, t.TempDir(), 1, 7)
	a.AppKey = newKey(t)
	withSecrets(t, a)
	if err := a.SetBackupPassword("open sesame"); err != nil {
		t.Fatal(err)
	}

	st := sweepBackup(t, a)
	if !st.Locked || !strings.HasSuffix(st.Files[0].Name, "-locked.age") {
		t.Fatalf("the backup is %v, locked %v", fileNames(st.Files), st.Locked)
	}
	raw := newestBackup(t, st)
	if _, err := backup.Open(raw, ""); err == nil {
		t.Fatal("the backup opens without the password")
	}
	archive, err := backup.Open(raw, "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range secretsOfAnInstance {
		if !holds(t, archive, secret) {
			t.Errorf("the locked backup does not carry %q", secret)
		}
	}
	if !carriesAccounts(t, archive) {
		t.Error("the locked backup does not carry the stored accounts")
	}
	if _, err := backup.Stage(t.TempDir(), archive, buildinfo.Version, nil); err != nil {
		t.Errorf("a restore refuses the backup: %v", err)
	}

	if err := a.SetBackupPassword(""); err != nil {
		t.Fatal(err)
	}
	if a.AutoBackupState().Locked {
		t.Error("the backups stay locked after the password was removed")
	}
}

// A password sealed under another app key does not stop the backups, which
// then go without the secrets and say why.
func TestABackupPasswordThatDoesNotOpenLeavesTheSecretsOut(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := backupApp(t, dir, 1, 7)
	withSecrets(t, a)
	if err := backup.OpenLock(dir, newKey(t)).Set("open sesame"); err != nil {
		t.Fatal(err)
	}

	st := sweepBackup(t, a)
	if st.Last == nil || st.Last.Error != "" || st.Last.SecretsLeftOut == "" {
		t.Fatalf("the run reads %+v", st.Last)
	}
	if !strings.HasSuffix(st.Files[0].Name, "-without-passwords.zip") {
		t.Errorf("the backup is %v", fileNames(st.Files))
	}
	if holds(t, newestBackup(t, st), "router-password") {
		t.Error("the backup holds the router password in the clear")
	}
}

func TestTheFortressExportFollowsTheBackupPassword(t *testing.T) {
	t.Parallel()
	a, _ := newImportApp(t)
	withSecrets(t, a)

	plain := readExport(t, a)
	if holds(t, plain, "router-password") {
		t.Error("the export without a backup password holds the router password")
	}

	if err := a.SetBackupPassword("open sesame"); err != nil {
		t.Fatal(err)
	}
	locked := readExport(t, a)
	archive, err := backup.Open(locked, "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	if !holds(t, archive, "router-password") {
		t.Error("the locked export does not carry the router password")
	}
}

func TestALockedExportComesBackWithTheBackupPassword(t *testing.T) {
	t.Parallel()
	source, _ := newImportApp(t)
	if err := source.SetBackupPassword("open sesame"); err != nil {
		t.Fatal(err)
	}
	locked := readExport(t, source)
	sealed, err := backup.Seal(newKey(t), readExport(t, source))
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, password string
		body           []byte
		want           string
	}{
		{"with the same password", "open sesame", locked, ""},
		{"without a password here", "", locked, "backup_locked"},
		{"with another password", "another one", locked, "wrong_backup_password"},
		{"sealed with another app key", "", sealed, "wrong_app_key"},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, dir := newImportApp(t)
			a.AppKey = newKey(t)
			if err := a.SetBackupPassword(c.password); err != nil {
				t.Fatal(err)
			}
			err := a.FortressImport(context.Background(), vault, bytes.NewReader(c.body), int64(len(c.body)))
			if refusalCode(err) != c.want || (c.want == "" && err != nil) {
				t.Errorf("FortressImport = %v, want %q", err, c.want)
			}
			if restoreWaits(t, dir) != (c.want == "") {
				t.Errorf("staged = %v", restoreWaits(t, dir))
			}
		})
	}
}

func TestTheRestoreCheckKnowsWhatTheInstanceKeeps(t *testing.T) {
	t.Parallel()
	a, _ := newImportApp(t)
	live, err := a.RestoreLive()
	if err != nil {
		t.Fatal(err)
	}
	if live.Accounts || live.Password || len(live.TaskPasswords) != 0 {
		t.Errorf("a fresh instance keeps %+v", live)
	}
	withSecrets(t, a)
	if live, err = a.RestoreLive(); err != nil {
		t.Fatal(err)
	}
	if !live.Accounts || len(live.TaskPasswords) != 1 || live.Settings.Reconnect.Password != "router-password" {
		t.Errorf("the instance keeps %+v", live)
	}
}

// withoutCredentials keeps the stored passwords out of a's backups and
// exports.
func withoutCredentials(t *testing.T, a *App) {
	t.Helper()
	cfg := a.Settings.Get()
	cfg.BackupCredentials = false
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestWithoutCredentialsTheAutomaticBackupLeavesTheSecretsOutDespiteThePassword(t *testing.T) {
	t.Parallel()
	a := backupApp(t, t.TempDir(), 1, 7)
	a.AppKey = newKey(t)
	withSecrets(t, a)
	withoutCredentials(t, a)
	if err := a.SetBackupPassword("open sesame"); err != nil {
		t.Fatal(err)
	}

	st := sweepBackup(t, a)
	if !strings.HasSuffix(st.Files[0].Name, "-without-passwords.zip") {
		t.Fatalf("the backup is %v", fileNames(st.Files))
	}
	if st.Last == nil || st.Last.SecretsLeftOut != "" {
		t.Errorf("a backup left without the secrets by choice reads %+v", st.Last)
	}
	raw := newestBackup(t, st)
	for _, secret := range secretsOfAnInstance {
		if holds(t, raw, secret) {
			t.Errorf("the backup holds %q", secret)
		}
	}
	if carriesAccounts(t, raw) {
		t.Error("the backup carries the stored accounts")
	}
	if !st.Locked {
		t.Error("switching the credentials off dropped the backup password")
	}
}

func TestWithoutCredentialsTheFortressExportLeavesTheSecretsOut(t *testing.T) {
	t.Parallel()
	a, _ := newImportApp(t)
	withSecrets(t, a)
	withoutCredentials(t, a)
	if err := a.SetBackupPassword("open sesame"); err != nil {
		t.Fatal(err)
	}
	if holds(t, readExport(t, a), "router-password") {
		t.Error("the export holds the router password")
	}
}

func TestADownloadWithoutAPasswordIsLockedWithTheBackupPasswordOnlyWithCredentials(t *testing.T) {
	t.Parallel()
	a, _ := newImportApp(t)
	if err := a.SetBackupPassword("stored"); err != nil {
		t.Fatal(err)
	}
	if got := a.ExportPassword(""); got != "stored" {
		t.Errorf("with credentials an empty password locks with %q", got)
	}
	withoutCredentials(t, a)
	if got := a.ExportPassword(""); got != "" {
		t.Errorf("without credentials an empty password locks with %q", got)
	}
	if got := a.ExportPassword("typed"); got != "typed" {
		t.Errorf("without credentials a typed password locks with %q", got)
	}
}

func TestALockedBackupHandedBackOpensWithoutCredentials(t *testing.T) {
	t.Parallel()
	source, _ := newImportApp(t)
	if err := source.SetBackupPassword("open sesame"); err != nil {
		t.Fatal(err)
	}
	locked := readExport(t, source)

	a, dir := newImportApp(t)
	withoutCredentials(t, a)
	if err := a.SetBackupPassword("open sesame"); err != nil {
		t.Fatal(err)
	}
	if err := a.FortressImport(context.Background(), vault, bytes.NewReader(locked), int64(len(locked))); err != nil {
		t.Fatalf("FortressImport = %v", err)
	}
	if !restoreWaits(t, dir) {
		t.Error("the backup is not staged")
	}
}
