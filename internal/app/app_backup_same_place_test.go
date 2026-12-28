package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/federation"
	"github.com/junkerderprovinz/knightloader/internal/store"
)

// backedUp returns the backup of a, locked with sourceBackupPassword.
func backedUp(t *testing.T, a *App) []byte {
	t.Helper()
	lockBackups(t, a, sourceBackupPassword)
	parts, err := a.PrepareBackup()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := a.WriteBackup(&buf, parts); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// restoredOver closes a and opens it again with archive restored over it.
func restoredOver(t *testing.T, a *App, archive []byte) *App {
	t.Helper()
	dir, key := a.DataDir, a.AppKey
	a.Close()
	plain, err := backup.Open(archive, sourceBackupPassword, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Stage(dir, plain, buildinfo.Version, key); err != nil {
		t.Fatal(err)
	}
	if applied, _, err := backup.ApplyPending(dir, key); err != nil || !applied {
		t.Fatalf("ApplyPending = %v, %v", applied, err)
	}
	again := openApp(t, dir, key)
	t.Cleanup(func() { again.Close() })
	return again
}

func switchSignIn(t *testing.T, a *App, doc string) {
	t.Helper()
	if _, err := a.Store.DB().Exec(`INSERT OR REPLACE INTO `+store.SignInTable+` (kind, id, data) VALUES ('meta', 'settings', ?)`, []byte(doc)); err != nil {
		t.Fatal(err)
	}
}

func TestARestoreSwitchesTheSignInOffOnlyWhereItIsOff(t *testing.T) {
	for name, c := range map[string]struct {
		live string
		off  bool
	}{
		"over one that asks":           {`{}`, false},
		"over one that is off as well": {`{"noSignIn":true}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			a := openApp(t, t.TempDir(), newKey(t))
			setPassword(t, a, "the-login-password")
			switchSignIn(t, a, `{"noSignIn":true}`)
			archive := backedUp(t, a)
			switchSignIn(t, a, c.live)
			a = restoredOver(t, a, archive)
			if got := a.SignIn.NoSignIn(); got != c.off {
				t.Errorf("after the restore the sign-in is off: %v, want %v", got, c.off)
			}
			if !signsIn(a, "the-login-password") {
				t.Error("the password does not sign in after the restore")
			}
		})
	}
}

func TestARestoreInTheSameGroupKeepsItsPhraseAndRemovals(t *testing.T) {
	for name, c := range map[string]struct {
		member string
		phrase string
		group  string
	}{
		"in the same place":  {"member-1", "new-phrase", "device removed"},
		"after joining anew": {"member-2", "old-phrase", "device approved"},
	} {
		t.Run(name, func(t *testing.T) {
			a := openApp(t, t.TempDir(), newKey(t))
			setPassword(t, a, "the-login-password")
			set := func(service, v string) {
				t.Helper()
				if err := a.Accounts.Set(service, v); err != nil {
					t.Fatal(err)
				}
			}
			set("torbox", "backed-up-key")
			set(federation.MemberAccount, "member-1")
			set(federation.SeedAccount, "old-phrase")
			set(federation.GroupAccount, "device approved")
			archive := backedUp(t, a)

			set("torbox", "later-key")
			set(federation.MemberAccount, c.member)
			set(federation.SeedAccount, "new-phrase")
			set(federation.GroupAccount, "device removed")
			a = restoredOver(t, a, archive)
			for service, want := range map[string]string{
				"torbox":                "backed-up-key",
				federation.SeedAccount:  c.phrase,
				federation.GroupAccount: c.group,
			} {
				if got, err := a.Accounts.Get(service); err != nil || got != want {
					t.Errorf("%s reads %q, %v, want %q", service, got, err, want)
				}
			}
		})
	}
}

func TestABackupBringsTheHostKeysOfItsServersAlong(t *testing.T) {
	const keys = "nas.example ssh-ed25519 AAAA\n"
	a := openApp(t, t.TempDir(), nil)
	setPassword(t, a, "the-login-password")
	if err := os.WriteFile(a.knownHostsPath(), []byte(keys), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := backedUp(t, a)
	a.Close()

	fresh := restoreOnto(t, archive, nil, nil)
	if got, err := os.ReadFile(filepath.Join(fresh.DataDir, "known_hosts")); err != nil || string(got) != keys {
		t.Errorf("the restored host keys read %q, %v", got, err)
	}
}
