package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/backup"
)

// lockPassword is the password the tests lock a downloaded backup with.
const lockPassword = "a-backup-password"

func newAppKey(t *testing.T) *appkey.Key {
	t.Helper()
	k, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// postBackup asks for a backup with the JSON body given.
func postBackup(t *testing.T, base string, body map[string]string) (*http.Response, []byte) {
	t.Helper()
	payload, _ := json.Marshal(body)
	resp, err := http.Post(base+"/api/system/backup", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, raw
}

// downloadLocked downloads a backup locked with password, or one without the
// secrets when password is empty, as it arrives. The login password of
// backupServer goes along, as the web's password question would send it.
func downloadLocked(t *testing.T, base, password string) (*http.Response, []byte) {
	t.Helper()
	resp, raw := postBackup(t, base, map[string]string{"password": password, "loginPassword": backupPassword})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST backup = %d: %s", resp.StatusCode, raw)
	}
	return resp, raw
}

// downloadArchive downloads a backup with every secret in it and opens it,
// which leaves the plain archive older builds wrote.
func downloadArchive(t *testing.T, base string) (*http.Response, []byte) {
	t.Helper()
	resp, raw := downloadLocked(t, base, lockPassword)
	archive, err := backup.Open(raw, lockPassword)
	if err != nil {
		t.Fatal(err)
	}
	return resp, archive
}

func archiveEntry(t *testing.T, archive []byte, name string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	f, err := zr.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func withRouterPassword(t *testing.T, a *app.App) {
	t.Helper()
	s := a.Settings.Get()
	s.Reconnect.Password = "correct-router-password"
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
}

func TestADownloadWithAPasswordIsLockedAndRestoresOnlyWithIt(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	withRouterPassword(t, a)

	resp, locked := downloadLocked(t, srv.URL, lockPassword)
	if !backup.IsLocked(locked) || bytes.Contains(locked, []byte("correct-router-password")) {
		t.Fatal("a backup downloaded with a password is readable without it")
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.HasSuffix(cd, `-locked.age"`) {
		t.Errorf("Content-Disposition = %q, want a -locked.age name", cd)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/octet-stream" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("Content-Type = %q with nosniff %q", ct, resp.Header.Get("X-Content-Type-Options"))
	}

	for password, want := range map[string]string{"": "restore.backupLocked", "not-it": "restore.backupPasswordWrong"} {
		for _, route := range []string{"/api/system/restore/check", "/api/system/restore"} {
			status, body := postRestore(t, srv.URL+route, locked, map[string]string{"backupPassword": password, "password": backupPassword})
			if status != http.StatusBadRequest || refusalCode(body) != want {
				t.Errorf("%s with backup password %q = %d %s, want 400 %s", route, password, status, body, want)
			}
		}
	}
	status, body := postRestore(t, srv.URL+"/api/system/restore", locked, map[string]string{"backupPassword": lockPassword, "password": backupPassword})
	if status != http.StatusAccepted {
		t.Fatalf("restoring with the backup password = %d: %s", status, body)
	}
}

func TestADownloadWithoutAPasswordLeavesTheSecretsOut(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	withRouterPassword(t, a)

	resp, archive := downloadLocked(t, srv.URL, "")
	if cd := resp.Header.Get("Content-Disposition"); !strings.HasSuffix(cd, `-without-passwords.zip"`) {
		t.Errorf("Content-Disposition = %q, want a -without-passwords.zip name", cd)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/zip" {
		t.Errorf("Content-Type = %q, want application/zip", ct)
	}
	if bytes.Contains(archiveEntry(t, archive, "settings.json"), []byte("correct-router-password")) {
		t.Error("a backup without a password carries the router password")
	}
	for _, name := range backup.SecretFiles {
		if archiveEntry(t, archive, name) != nil {
			t.Errorf("a backup without a password carries %s", name)
		}
	}

	status, body := postMultipartFile(t, srv.URL+"/api/system/restore/check", "file", "backup.zip", archive)
	var report backup.Report
	if err := json.Unmarshal(body, &report); status != http.StatusOK || err != nil {
		t.Fatalf("check = %d %s", status, body)
	}
	if !report.WithoutSecrets || len(report.ReEnter) != 0 {
		t.Errorf("checked on its own instance = %+v, want without secrets and nothing to enter again", report)
	}

	_, fresh := backupServer(t)
	_, body = postMultipartFile(t, fresh.URL+"/api/system/restore/check", "file", "backup.zip", archive)
	if err := json.Unmarshal(body, &report); err != nil || !slices.Contains(report.ReEnter, "router") {
		t.Errorf("checked on another instance = %s, want the router to enter again", body)
	}
}

// Every stored password leaves only for a sign-in from moments ago, as a
// restore does, since a session on a screen nobody watches or a token could
// otherwise pick a password of its own and take them all.
func TestALockedBackupWantsTheLoginPasswordTypedAgain(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	for login, want := range map[string]string{"": "signInAgain", "not-it": "passwordWrong"} {
		resp, body := postBackup(t, srv.URL, map[string]string{"password": lockPassword, "loginPassword": login})
		if resp.StatusCode != http.StatusForbidden || !bytes.Contains(body, []byte(want)) {
			t.Errorf("a locked download with login password %q = %d %.120s, want 403 %s", login, resp.StatusCode, body, want)
		}
		code, _, raw := sendJSON(t, http.DefaultClient, http.MethodPut, srv.URL+"/api/system/backup-password",
			map[string]string{"password": lockPassword, "loginPassword": login})
		if code != http.StatusForbidden || !bytes.Contains(raw, []byte(want)) {
			t.Errorf("setting the backup password with login password %q = %d %.120s, want 403 %s", login, code, raw, want)
		}
	}
	if resp, body := postBackup(t, srv.URL, map[string]string{"password": ""}); resp.StatusCode != http.StatusOK {
		t.Errorf("a download without the stored passwords = %d %.120s, want 200", resp.StatusCode, body)
	}
	if code, _, raw := sendJSON(t, http.DefaultClient, http.MethodPut, srv.URL+"/api/system/backup-password", map[string]string{"password": ""}); code != http.StatusOK {
		t.Errorf("removing the backup password = %d %.120s, want 200", code, raw)
	}
}

func TestTheBackupDownloadTakesNoPasswordInTheAddress(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	resp, err := http.Get(srv.URL + "/api/system/backup?password=" + lockPassword)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode < 400 {
		t.Errorf("GET backup = %d, want a refusal", resp.StatusCode)
	}
}

func TestTheBackupPasswordIsShownOnlyAsSet(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	put := func(password string) app.AutoBackupState {
		t.Helper()
		code, _, body := sendJSON(t, http.DefaultClient, http.MethodPut, srv.URL+"/api/system/backup-password",
			map[string]string{"password": password, "loginPassword": backupPassword})
		if code != http.StatusOK {
			t.Fatalf("PUT backup-password = %d %s", code, body)
		}
		if password != "" && bytes.Contains(body, []byte(password)) {
			t.Fatal("the answer carries the backup password")
		}
		var st app.AutoBackupState
		if err := json.Unmarshal(body, &st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	if st := put(lockPassword); !st.Locked || !a.BackupLock.On() {
		t.Fatal("a backup password set is not shown as locked")
	}
	if a.AutoBackupState().Locked != true {
		t.Error("GET backups does not say the backups are locked")
	}
	if st := put(""); st.Locked || a.BackupLock.On() {
		t.Fatal("removing the backup password left it set")
	}
}

func TestASealedBackupIsRefusedWithoutItsKey(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	key := newAppKey(t)
	_, archive := downloadArchive(t, srv.URL)
	sealed, err := backup.Seal(key, archive)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		key  *appkey.Key
		code string
	}{
		{"no key", nil, "restore.appKeyMissing"},
		{"another key", newAppKey(t), "restore.appKeyWrong"},
	} {
		b, other := backupServer(t)
		b.AppKey = tc.key
		status, body := postMultipartFile(t, other.URL+"/api/system/restore", "file", "backup.zip.sealed", sealed)
		var refusal struct {
			Code  string `json:"code"`
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &refusal)
		if status != http.StatusBadRequest || refusal.Code != tc.code {
			t.Errorf("%s: restore = %d %s, want 400 with code %s", tc.name, status, body, tc.code)
		}
		if !strings.Contains(refusal.Error, appkey.EnvVar) {
			t.Errorf("%s: the refusal %q does not say which key is needed", tc.name, refusal.Error)
		}
	}

	b, same := backupServer(t)
	b.AppKey = key
	if status, body := postRestore(t, same.URL+"/api/system/restore", sealed, map[string]string{"password": backupPassword}); status != http.StatusAccepted {
		t.Errorf("restoring a sealed backup with its own key = %d %s", status, body)
	}
}

func TestTheSecurityPageSaysWhetherAnAppKeyIsSet(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	read := func() map[string]any {
		resp, err := http.Get(srv.URL + "/api/system/access")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := read()["appKey"]; got != false {
		t.Fatalf("appKey = %v without a key, want false", got)
	}
	a.AppKey = newAppKey(t)
	state := read()
	if got := state["appKey"]; got != true {
		t.Fatalf("appKey = %v with a key, want true", got)
	}
	if _, ok := state["appKeyCopiesUntil"]; ok {
		t.Fatal("appKeyCopiesUntil is set with no copies in the data folder")
	}
	made := time.Now()
	if _, err := appkey.KeepCopies(a.DataDir, []string{"settings.json", access.KeyFile}, made); err != nil {
		t.Fatal(err)
	}
	until, _ := read()["appKeyCopiesUntil"].(string)
	if got, err := time.Parse(time.RFC3339, until); err != nil || got.Before(made.Add(appkey.CopiesKept-time.Second)) {
		t.Fatalf("appKeyCopiesUntil = %q, want about seven days from now", until)
	}
}

func TestASealedBackupRestoresElsewhereWithItsKeyGiven(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	key := newAppKey(t)
	_, archive := downloadArchive(t, srv.URL)
	sealed, err := backup.Seal(key, archive)
	if err != nil {
		t.Fatal(err)
	}

	for name, other := range map[string]*appkey.Key{"another key": newAppKey(t), "no key": nil} {
		b, srv := backupServer(t)
		b.AppKey = other
		if status, body := postRestore(t, srv.URL+"/api/system/restore", sealed, map[string]string{"appKey": key.Hex(), "password": backupPassword}); status != http.StatusAccepted {
			t.Errorf("%s: restore with the source's key = %d %s", name, status, body)
		}
	}

	_, other := backupServer(t)
	status, body := postRestore(t, other.URL+"/api/system/restore", sealed, map[string]string{"appKey": "not a key"})
	if status != http.StatusBadRequest || !strings.Contains(string(body), "restore.appKeyInvalid") {
		t.Errorf("a key that does not parse = %d %s, want restore.appKeyInvalid", status, body)
	}
}

// Without a login password there is nothing to type again, so a locked
// download and the backup password go through as they are.
func TestALockedBackupAsksNothingMoreWithoutALoginPassword(t *testing.T) {
	t.Parallel()
	_, srv := openBackupServer(t)
	if resp, body := postBackup(t, srv.URL, map[string]string{"password": lockPassword}); resp.StatusCode != http.StatusOK {
		t.Errorf("a locked download without a login password = %d %.120s, want 200", resp.StatusCode, body)
	}
	code, _, raw := sendJSON(t, http.DefaultClient, http.MethodPut, srv.URL+"/api/system/backup-password", map[string]string{"password": lockPassword})
	if code != http.StatusOK {
		t.Errorf("setting the backup password without a login password = %d %.120s, want 200", code, raw)
	}
}

// With a backup password stored, a download that names none is locked with
// the stored one, so the export asks for nothing a schedule already knows.
func TestADownloadWithoutAPasswordIsLockedWithTheStoredOne(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	code, _, raw := sendJSON(t, http.DefaultClient, http.MethodPut, srv.URL+"/api/system/backup-password",
		map[string]string{"password": lockPassword, "loginPassword": backupPassword})
	if code != http.StatusOK {
		t.Fatalf("PUT backup-password = %d %s", code, raw)
	}
	if resp, body := postBackup(t, srv.URL, map[string]string{"password": ""}); resp.StatusCode != http.StatusForbidden || !bytes.Contains(body, []byte("signInAgain")) {
		t.Errorf("a download locked with the stored password without signing in again = %d %.120s, want 403 signInAgain", resp.StatusCode, body)
	}
	resp, locked := downloadLocked(t, srv.URL, "")
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "-locked") {
		t.Errorf("the download is called %q, want a locked one", resp.Header.Get("Content-Disposition"))
	}
	if _, err := backup.Open(locked, lockPassword); err != nil {
		t.Errorf("the stored password does not open the download: %v", err)
	}
}

func TestADownloadWithoutAPasswordLeavesTheSecretsOutWithoutCredentials(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	code, _, raw := sendJSON(t, http.DefaultClient, http.MethodPut, srv.URL+"/api/system/backup-password",
		map[string]string{"password": lockPassword, "loginPassword": backupPassword})
	if code != http.StatusOK {
		t.Fatalf("PUT backup-password = %d %s", code, raw)
	}
	cfg := a.Settings.Get()
	cfg.BackupCredentials = false
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}

	resp, plain := downloadLocked(t, srv.URL, "")
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "-without-passwords") {
		t.Errorf("the download is called %q, want one without passwords", resp.Header.Get("Content-Disposition"))
	}
	if _, err := backup.Open(plain, ""); err != nil {
		t.Errorf("the download is locked: %v", err)
	}
	if _, typed := downloadLocked(t, srv.URL, "typed"); func() bool { _, err := backup.Open(typed, "typed"); return err != nil }() {
		t.Error("a typed password does not lock the download")
	}
}
