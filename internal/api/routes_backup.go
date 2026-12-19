package api

// Backup and restore. The archive bundles the SQLite store and settings.json,
// which is also where the rule sets and the timetable live. It carries the
// secrets only locked with a password, and leaves them out without one. The
// automatic backups are the same archive, written into the data directory on
// a schedule and locked with the backup password. See internal/backup for why
// a restore validates everything up front but applies nothing until the next
// process start.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/store"
)

func registerBackup(reg *Registry, a *app.App) {
	reg.Add(http.MethodPost, "/api/system/backup",
		"download the store and settings as one archive. With a password in the body, or else the backup password when one is set and backupCredentials is on, every stored password goes in, locked with it, and without either they stay out. With a lock and a login password set, the login password has to be entered again in loginPassword, unless the sign-in is from moments ago",
		func(w http.ResponseWriter, r *http.Request) {
			var body backupPasswordBody
			if !decodeJSONUpTo(w, r, &body, maxPasswordBody) {
				return
			}
			body.Password = a.ExportPassword(body.Password)
			if !body.allowed(a, w, r) {
				return
			}
			downloadBackup(w, a, body.Password)
		})

	reg.Add(http.MethodPut, "/api/system/backup-password",
		"set the password the automatic backups are locked with, or remove it with an empty one; without it they leave every stored password out. Setting one wants the login password as the download does",
		func(w http.ResponseWriter, r *http.Request) {
			var body backupPasswordBody
			if !decodeJSONUpTo(w, r, &body, maxPasswordBody) || !body.allowed(a, w, r) {
				return
			}
			if err := a.SetBackupPassword(body.Password); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, a.AutoBackupState())
		})

	reg.Add(http.MethodGet, "/api/system/backups",
		"the automatic backups in the data directory, when the next one is due and how the last run went",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, a.AutoBackupState())
		})

	reg.Add(http.MethodGet, "/api/system/backups/{name}",
		"download one automatic backup, locked with the backup password or without the stored passwords",
		func(w http.ResponseWriter, r *http.Request) {
			downloadAutoBackup(w, r, a)
		})

	reg.Add(http.MethodPost, "/api/system/restore/check",
		"validate an uploaded backup without staging it, and say whether it comes from an instance in a pairing group, what becomes of the login and which secrets a backup without them leaves to enter again",
		func(w http.ResponseWriter, r *http.Request) {
			data, ok := readUpload(w, r, a)
			if !ok {
				return
			}
			if report, ok := checkUpload(w, a, data); ok {
				writeJSON(w, report)
			}
		})

	reg.Add(http.MethodPost, "/api/system/restore",
		"validate an uploaded backup and stage it; a restart applies it. A locked backup needs its password in the form field backupPassword. With a login password set it has to be entered again in the form field password, unless the sign-in is from moments ago",
		func(w http.ResponseWriter, r *http.Request) {
			uploadRestore(w, r, a)
		})
}

// maxPasswordBody bounds the body that carries a backup password.
const maxPasswordBody = 64 << 10

// backupPasswordBody is what the download and the backup password take.
type backupPasswordBody struct {
	Password      string `json:"password"`
	LoginPassword string `json:"loginPassword"`
}

// allowed reports whether every stored password may leave for this request,
// and answers it otherwise. A password lets them leave, so it wants a fresh
// sign-in, as a restore does: a session on a screen nobody watches could
// otherwise pick one of its own and take every secret, app key or not.
func (b backupPasswordBody) allowed(a *app.App, w http.ResponseWriter, r *http.Request) bool {
	return b.Password == "" || freshSignIn(a, w, r, b.LoginPassword)
}

// downloadBackup sends the archive. The password comes in the body, never in
// the address, which access logs and the browser's history keep.
func downloadBackup(w http.ResponseWriter, a *app.App, password string) {
	parts, err := a.PrepareBackup(password)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer parts.Discard()

	// Locking needs the whole archive, so a failure can still be answered
	// as one.
	var buf bytes.Buffer
	if err := a.WriteBackup(&buf, parts); err != nil {
		http.Error(w, "could not build the backup: "+err.Error(), http.StatusInternalServerError)
		return
	}
	name := backup.DownloadName(time.Now(), parts.Locked())
	w.Header().Set("Content-Type", backupType(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(buf.Bytes())
}

// backupType is the content type of a backup file by its name.
func backupType(name string) string {
	if strings.HasSuffix(name, ".zip") {
		return "application/zip"
	}
	return "application/octet-stream"
}

// downloadAutoBackup sends one automatic backup from the backups folder. The
// name is checked against the names the schedule writes before it becomes a
// path, so nothing else in the data directory can be reached through it.
func downloadAutoBackup(w http.ResponseWriter, r *http.Request, a *app.App) {
	name := r.PathValue("name")
	if _, ok := backup.ParseAutoName(name); !ok {
		http.Error(w, "there is no automatic backup called "+name, http.StatusNotFound)
		return
	}
	f, err := os.Open(filepath.Join(a.AutoBackupDir(), name))
	if err != nil {
		http.Error(w, "there is no automatic backup called "+name, http.StatusNotFound)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", backupType(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	// Too late for http.Error once this starts, as with the log files.
	_, _ = io.Copy(w, f)
}

// readUpload reads and opens the backup a restore route was sent, and answers
// the request itself when it cannot.
func readUpload(w http.ResponseWriter, r *http.Request, a *app.App) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, backup.MaxUploadBytes+1<<20)
	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "send the backup as a multipart form field named \"file\"", http.StatusBadRequest)
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, backup.MaxUploadBytes+1))
	if err != nil {
		http.Error(w, "could not read the uploaded backup", http.StatusBadRequest)
		return nil, false
	}
	if len(data) > backup.MaxUploadBytes {
		http.Error(w, fmt.Sprintf("a backup over %d bytes is refused", backup.MaxUploadBytes), http.StatusRequestEntityTooLarge)
		return nil, false
	}

	// The app key of the instance that made the backup, for one sealed under
	// another key than this instance's.
	var uploadKey *appkey.Key
	if v := r.FormValue("appKey"); strings.TrimSpace(v) != "" {
		if uploadKey, err = appkey.Parse(v); err != nil {
			writeRefusal(w, http.StatusBadRequest, "restore.appKeyInvalid", err.Error(), nil)
			return nil, false
		}
	}
	data, err = backup.Open(data, r.FormValue("backupPassword"), a.AppKey, uploadKey)
	switch {
	case err == nil:
		return data, true
	case errors.Is(err, backup.ErrNeedsKey):
		writeRefusal(w, http.StatusBadRequest, "restore.appKeyMissing", err.Error(), nil)
	case errors.Is(err, backup.ErrWrongKey):
		writeRefusal(w, http.StatusBadRequest, "restore.appKeyWrong", err.Error(), nil)
	case errors.Is(err, backup.ErrLocked):
		writeRefusal(w, http.StatusBadRequest, "restore.backupLocked", err.Error(), nil)
	case errors.Is(err, backup.ErrLockPassword):
		writeRefusal(w, http.StatusBadRequest, "restore.backupPasswordWrong", err.Error(), nil)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
	return nil, false
}

// checkUpload validates an upload as a restore would take it, and answers the
// request itself when it cannot.
func checkUpload(w http.ResponseWriter, a *app.App, data []byte) (backup.Report, bool) {
	live, err := a.RestoreLive()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return backup.Report{}, false
	}
	report, err := backup.Check(data, buildinfo.Version, live)
	return report, refuseStage(w, err)
}

// refuseStage answers a bundle that failed validation and reports whether it
// passed.
func refuseStage(w http.ResponseWriter, err error) bool {
	if errors.Is(err, store.ErrNewerSchema) {
		writeRefusal(w, http.StatusBadRequest, "restore.newerSchema", err.Error(), nil)
		return false
	}
	if err != nil {
		// Verbatim: every error validation returns names which check failed.
		// "invalid file" would send somebody re-uploading the same broken
		// archive.
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func uploadRestore(w http.ResponseWriter, r *http.Request, a *app.App) {
	data, ok := readUpload(w, r, a)
	if !ok {
		return
	}
	if _, ok := checkUpload(w, a, data); !ok {
		return
	}
	// A backup can bring a login that locks the owner out, and always brings
	// its pairing and its assistants' tokens, so a session left open on an
	// unattended screen is not enough, as for the phrase.
	if !freshSignIn(a, w, r, r.FormValue("password")) {
		return
	}
	manifest, err := backup.Stage(a.DataDir, data, buildinfo.Version, a.AppKey)
	if !refuseStage(w, err) {
		return
	}

	// The bundle is staged either way; RequestExit only decides whether this
	// process can also trigger the restart that applies it. A container
	// restarted on its supervisor's schedule still finds the staged restore
	// on its next boot, through backup.ApplyPending.
	restarting := a.RequestExit != nil && a.RequestExit(true)
	status := "validated and staged; restart the server to apply it"
	if restarting {
		status = "validated and staged; the server is restarting to apply it"
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]any{
		"manifest":   manifest,
		"restarting": restarting,
		"status":     status,
	})
}
