package masterkey

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

type memStore struct {
	key    *appkey.Key
	setErr error
}

func (m *memStore) Set(k *appkey.Key) error {
	if m.setErr != nil {
		return m.setErr
	}
	m.key = k
	return nil
}

func (m *memStore) Delete() error {
	m.key = nil
	return nil
}

func newKey(t *testing.T) *appkey.Key {
	t.Helper()
	k, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestTheWrappedKeyOpensWithItsPasswordOnly(t *testing.T) {
	dir, key := t.TempDir(), newKey(t)
	if err := Wrap(dir, "correct horse", key, DefaultLockAfter); err != nil {
		t.Fatal(err)
	}
	got, err := Open(dir, "correct horse")
	if err != nil || got.Hex() != key.Hex() {
		t.Fatalf("Open = %v; want the wrapped key", err)
	}
	if _, err := Open(dir, "correct hors"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("a wrong password gave %v; want ErrWrongPassword", err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, FileName))
	if bytes.Contains(b, []byte(key.Hex())) {
		t.Fatal("the key file holds the key readable")
	}
}

func TestAKeyFileWithAnAbsurdCostIsRefusedBeforeDeriving(t *testing.T) {
	dir := t.TempDir()
	if err := Wrap(dir, "correct horse", newKey(t), DefaultLockAfter); err != nil {
		t.Fatal(err)
	}
	s, err := read(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.Memory = 64 << 20
	if err := write(dir, s); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, "correct horse"); !errors.Is(err, ErrDamaged) {
		t.Fatalf("Open = %v; want ErrDamaged", err)
	}
}

func TestChangingThePasswordKeepsTheKey(t *testing.T) {
	dir, key := t.TempDir(), newKey(t)
	sealed, err := key.SealString("settings", "hoster login")
	if err != nil {
		t.Fatal(err)
	}
	g := Running(dir, key, &memStore{key: key}, false)
	if err := g.SetPassword("", "first password"); err != nil {
		t.Fatal(err)
	}
	if err := g.SetPassword("not it", "second password"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("a change with the wrong current password gave %v", err)
	}
	if err := g.SetPassword("first password", "second password"); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, "first password"); !errors.Is(err, ErrWrongPassword) {
		t.Fatal("the old password still opens the key")
	}
	got, err := Open(dir, "second password")
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := got.OpenString("settings", sealed); err != nil || plain != "hoster login" {
		t.Fatal("what the key sealed before the change no longer opens")
	}
}

func TestTheFirstPasswordTakesTheKeyOutOfTheCredentialStore(t *testing.T) {
	dir, key := t.TempDir(), newKey(t)
	copies := filepath.Join(dir, appkey.CopiesPrefix+"20260101-000000")
	if err := os.MkdirAll(copies, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copies, "settings.json"), []byte(`{"secret":"plain"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &memStore{key: key}
	g := Running(dir, key, store, false)
	if err := g.SetPassword("", "short"); !errors.Is(err, ErrTooShort) {
		t.Fatalf("a short password gave %v", err)
	}
	if err := g.SetPassword("", "long enough"); err != nil {
		t.Fatal(err)
	}
	if store.key != nil {
		t.Fatal("the credential store still holds the key")
	}
	if _, err := os.Stat(copies); !os.IsNotExist(err) {
		t.Fatal("the readable copies from before the key are still there")
	}
	if st := g.Status(); !st.Set || st.Restart || st.Locked {
		t.Fatalf("status = %+v", st)
	}
}

func TestAPasswordOverNoKeyMakesOneForTheNextStart(t *testing.T) {
	dir := t.TempDir()
	g := Running(dir, nil, nil, false)
	if err := g.SetPassword("", "long enough"); err != nil {
		t.Fatal(err)
	}
	if !g.Status().Restart {
		t.Fatal("the status does not ask for the restart that seals the folder")
	}
	if _, err := Open(dir, "long enough"); err != nil {
		t.Fatal(err)
	}
	if err := g.Remove("long enough"); err != nil {
		t.Fatalf("removing an unused password: %v", err)
	}
	if Exists(dir) {
		t.Fatal("the key file stayed")
	}
}

func TestRemovingThePasswordHandsTheKeyBack(t *testing.T) {
	dir, key := t.TempDir(), newKey(t)
	store := &memStore{key: key}
	g := Running(dir, key, store, false)
	if err := g.SetPassword("", "long enough"); err != nil {
		t.Fatal(err)
	}
	if err := g.Remove("wrong one"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("Remove with a wrong password gave %v", err)
	}
	store.setErr = errors.New("locked keychain")
	if err := g.Remove("long enough"); err == nil || !Exists(dir) {
		t.Fatal("a store that refused the key still lost the password, and with it the key")
	}
	store.setErr = nil
	if err := g.Remove("long enough"); err != nil {
		t.Fatal(err)
	}
	if Exists(dir) || store.key == nil || store.key.Hex() != key.Hex() {
		t.Fatal("the key did not go back to the credential store")
	}
	if err := Running(dir, key, nil, false).SetPassword("", "long enough"); err != nil {
		t.Fatal(err)
	}
	if err := Running(dir, key, nil, false).Remove("long enough"); !errors.Is(err, ErrNoStore) {
		t.Fatalf("Remove without a credential store gave %v; want ErrNoStore", err)
	}
}

func TestAWriteCutShortLeavesTheOldPasswordWorking(t *testing.T) {
	dir, key := t.TempDir(), newKey(t)
	if err := Wrap(dir, "old password", key, DefaultLockAfter); err != nil {
		t.Fatal(err)
	}
	// What a crash during Wrap leaves: a temporary file beside the old one.
	if err := os.WriteFile(filepath.Join(dir, "."+FileName+".tmp-x"), []byte(`{"version":1,"sea`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Open(dir, "old password"); err != nil || got.Hex() != key.Hex() {
		t.Fatalf("Open = %v after a cut-off write", err)
	}
}

func TestAStartAfterACrashBetweenFileAndStoreEmptiesTheStore(t *testing.T) {
	dir, key := t.TempDir(), newKey(t)
	if err := Wrap(dir, "long enough", key, DefaultLockAfter); err != nil {
		t.Fatal(err)
	}
	store := &memStore{key: key}
	Running(dir, key, store, false)
	if store.key != nil {
		t.Fatal("the key stayed in the credential store beside the password")
	}
	other := &memStore{key: newKey(t)}
	Running(dir, other.key, other, false)
	if other.key == nil {
		t.Fatal("a store holding another key was emptied")
	}
}

func TestTheWindowLocksWhenIdleAndOpensWithThePassword(t *testing.T) {
	dir, key := t.TempDir(), newKey(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	g := Running(dir, key, nil, false)
	g.now = func() time.Time { return now }
	g.Lock()
	if g.Locked() {
		t.Fatal("the window locked without a master password")
	}
	if err := g.SetPassword("", "long enough"); err != nil {
		t.Fatal(err)
	}
	if err := g.SetLockAfter(15 * time.Minute); err != nil {
		t.Fatal(err)
	}
	var seen []bool
	g.OnChange(func(locked bool) { seen = append(seen, locked) })
	now = now.Add(14 * time.Minute)
	g.lockIfIdle()
	g.Touch()
	now = now.Add(14 * time.Minute)
	g.lockIfIdle()
	if g.Locked() {
		t.Fatal("the window locked while in use")
	}
	now = now.Add(time.Minute)
	g.lockIfIdle()
	if !g.Locked() {
		t.Fatal("the window stayed open after 15 idle minutes")
	}
	if err := g.Unlock("nope nope"); !errors.Is(err, ErrWrongPassword) || !g.Locked() {
		t.Fatal("a wrong password unlocked the window")
	}
	if err := g.Unlock("long enough"); err != nil || g.Locked() {
		t.Fatalf("the right password did not unlock: %v", err)
	}
	if len(seen) != 2 || !seen[0] || seen[1] {
		t.Fatalf("changes = %v; want lock, then unlock", seen)
	}
	if err := g.SetLockAfter(0); err != nil {
		t.Fatal(err)
	}
	now = now.Add(48 * time.Hour)
	g.lockIfIdle()
	if g.Locked() || LockAfter(dir) != 0 {
		t.Fatal("never locking did not hold")
	}
}

func TestAWaitingStartHandsTheKeyOnAndStaysLocked(t *testing.T) {
	dir, key := t.TempDir(), newKey(t)
	if err := Wrap(dir, "long enough", key, DefaultLockAfter); err != nil {
		t.Fatal(err)
	}
	var got *appkey.Key
	g := AtStart(dir, func(k *appkey.Key) { got = k })
	if err := g.Unlock("wrong guess"); !errors.Is(err, ErrWrongPassword) || got != nil {
		t.Fatal("a wrong password reached the boot")
	}
	if err := g.Unlock("long enough"); err != nil || got == nil || got.Hex() != key.Hex() {
		t.Fatalf("the boot did not get the key: %v", err)
	}
	if !g.Locked() {
		t.Fatal("the waiting start unlocked although it has no app to show")
	}
}

func TestAKeyFromTheVariableTakesNoPassword(t *testing.T) {
	g := Running(t.TempDir(), newKey(t), nil, true)
	if err := g.SetPassword("", "long enough"); !errors.Is(err, ErrKeyFromEnv) || g.Status().Available {
		t.Fatalf("SetPassword = %v with the key from %s", err, appkey.EnvVar)
	}
}

func TestTheWindowStaysOpenWhenIdleUntilAnIdleTimeIsPicked(t *testing.T) {
	dir, key := t.TempDir(), newKey(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	g := Running(dir, key, nil, false)
	g.now = func() time.Time { return now }
	if err := g.SetPassword("", "long enough"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(48 * time.Hour)
	g.lockIfIdle()
	if g.Locked() {
		t.Fatal("the window locked when idle although no idle time was picked")
	}
}
