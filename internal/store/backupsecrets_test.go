package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/signin"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

func TestASnapshotWithoutSecretsHoldsNone(t *testing.T) {
	dir := t.TempDir()
	key := newKey(t)
	live := openAt(t, filepath.Join(dir, "live.db"), key)
	defer live.Close()
	for _, task := range []*core.Task{withPasswords("a"), {ID: "b", Name: "plain.bin", CreatedAt: time.Now()}} {
		if err := live.Save(task); err != nil {
			t.Fatal(err)
		}
	}
	if err := signInStore(t, live).Apply(context.Background(), signin.Doc{Kind: "account", ID: "owner", Data: []byte(`{"id":"owner","password":"owner-hash"}`)}); err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(dir, "snapshot.db")
	if err := live.BackupTo(snapshot); err != nil {
		t.Fatal(err)
	}
	if err := OpenPasswordsIn(snapshot, key); err != nil {
		t.Fatal(err)
	}

	tasks, err := StripSecretsIn(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tasks, []string{"a"}) {
		t.Errorf("the tasks that lost a password are %v, want [a]", tasks)
	}
	raw, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{archivePassword, downloadPassword, "owner-hash"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("the snapshot still holds %q", secret)
		}
	}
	stripped := openAt(t, snapshot, nil)
	defer stripped.Close()
	if ok, err := stripped.SignInHasPassword(); err != nil || ok {
		t.Errorf("the snapshot keeps the sign-in: %v, %v", ok, err)
	}
	if all, _ := stripped.All(); len(all) != 2 {
		t.Errorf("the snapshot has %d tasks, want both", len(all))
	}
	if ok, err := live.SignInHasPassword(); err != nil || !ok {
		t.Error("stripping the snapshot took the live sign-in")
	}
	if p, d := stored(t, live, "a"); p == "" || d == "" {
		t.Error("stripping the snapshot took the live passwords")
	}
}

func TestARestoreKeepsTheTaskPasswordsTheInstanceHas(t *testing.T) {
	dir := t.TempDir()
	key := newKey(t)
	livePath := filepath.Join(dir, "live.db")
	live := openAt(t, livePath, key)
	for _, task := range []*core.Task{withPasswords("a"), withPasswords("b")} {
		if err := live.Save(task); err != nil {
			t.Fatal(err)
		}
	}
	if ids, err := live.TasksWithPasswords(); err != nil || !slices.Equal(ids, []string{"a", "b"}) {
		t.Errorf("TasksWithPasswords = %v, %v", ids, err)
	}
	live.Close()

	restored := openAt(t, filepath.Join(dir, "restored.db"), key)
	defer restored.Close()
	for _, task := range []*core.Task{
		{ID: "a", Name: "file.rar", CreatedAt: time.Now()},
		{ID: "b", Name: "file.rar", CreatedAt: time.Now(), Password: "from the backup"},
		{ID: "c", Name: "new.rar", CreatedAt: time.Now()},
	} {
		if err := restored.Save(task); err != nil {
			t.Fatal(err)
		}
	}
	if err := restored.KeepPasswordsFrom(livePath); err != nil {
		t.Fatal(err)
	}
	got := map[string]*core.Task{}
	all, _ := restored.All()
	for _, task := range all {
		got[task.ID] = task
	}
	if got["a"].Password != archivePassword || got["a"].DownloadPassword != downloadPassword {
		t.Errorf("task a came back with %q and %q", got["a"].Password, got["a"].DownloadPassword)
	}
	if got["b"].Password != "from the backup" {
		t.Errorf("a password the backup brought became %q", got["b"].Password)
	}
	if got["c"].Password != "" {
		t.Errorf("a task the instance never had got %q", got["c"].Password)
	}
}

func TestASnapshotWithoutSecretsKeepsTheLinksButNotTheirLogins(t *testing.T) {
	dir := t.TempDir()
	live := openAt(t, filepath.Join(dir, "live.db"), newKey(t))
	defer live.Close()
	const login = "https://member:link-login-secret@host.example/file.bin?tp=tracker-passkey"
	task := &core.Task{ID: "a", URL: login, Name: login, Source: login, Status: core.StatusDone, CreatedAt: time.Now()}
	if err := live.Save(task); err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(dir, "snapshot.db")
	if err := live.BackupTo(snapshot); err != nil {
		t.Fatal(err)
	}

	if _, err := StripSecretsIn(snapshot); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("link-login-secret")) {
		t.Error("the snapshot still holds the login of a link")
	}
	stripped := openAt(t, snapshot, nil)
	defer stripped.Close()
	got, err := stripped.All()
	if err != nil || len(got) != 1 {
		t.Fatalf("the snapshot has %d tasks, %v", len(got), err)
	}
	const want = "https://host.example/file.bin?tp=tracker-passkey"
	if got[0].URL != want || got[0].Source != want || got[0].Name != want {
		t.Errorf("the task reads %q, %q, %q, want %q for each", got[0].URL, got[0].Source, got[0].Name, want)
	}
	if history, err := stripped.History(10); err != nil || len(history) != 1 || history[0].URL != want {
		t.Errorf("the history reads %+v, %v, want one entry at %q", history, err, want)
	}
}
