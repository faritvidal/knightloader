package api

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/masterkey"
	"github.com/junkerderprovinz/parleyport/kit/group"
)

const masterPath = "/api/masterpassword"

// LockedHandler serves a desktop start that waits for the master password:
// the interface, so it can ask for the password, and the master password's
// own routes. Everything else is refused as locked, since no app runs yet.
func LockedHandler(g *masterkey.Guard) http.Handler {
	return withBasePath(masterGate(g, nil))
}

// masterGate puts the master password in front of next. While the window is
// locked it serves only the interface's files and the unlock; a phone, an
// extension or another instance of the group is told the desktop app is
// locked and never reaches the password routes at all.
func masterGate(g *masterkey.Guard, next http.Handler) http.Handler {
	spa := spaHandler()
	master := sameOrigin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { serveMaster(g, w, r) }))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == masterPath || strings.HasPrefix(path, masterPath+"/") {
			if fromGroup(r) {
				refuseGroup(w)
				return
			}
			master.ServeHTTP(w, r)
			return
		}
		// kit/group checks who calls on its direct route, as over the relay,
		// and a member's call comes back through here refused as locked. What
		// the group itself settles, such as an approval made on another
		// instance, still has to land.
		if next != nil && (!g.Locked() || path == group.DirectPath) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet && !strings.HasPrefix(path, "/api/") && !fromGroup(r) {
			spa.ServeHTTP(w, r)
			return
		}
		writeRefusal(w, http.StatusLocked, "desktopLocked", "the desktop app is locked; unlock it with the master password at the computer", nil)
	})
}

func serveMaster(g *masterkey.Guard, w http.ResponseWriter, r *http.Request) {
	sub := strings.TrimPrefix(r.URL.Path, masterPath)
	switch {
	case sub == "" && r.Method == http.MethodGet:
		writeJSON(w, g.Status())
	case sub == "/unlock" && r.Method == http.MethodPost:
		var body struct {
			Password string `json:"password"`
		}
		if !decodeJSONUpTo(w, r, &body, 4<<10) {
			return
		}
		if err := g.Unlock(body.Password); err != nil {
			refuseMaster(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case g.Locked():
		writeRefusal(w, http.StatusLocked, "desktopLocked", "the desktop app is locked", nil)
	case sub == "/lock" && r.Method == http.MethodPost:
		g.Lock()
		w.WriteHeader(http.StatusNoContent)
	case sub == "/activity" && r.Method == http.MethodPost:
		g.Touch()
		w.WriteHeader(http.StatusNoContent)
	case sub == "" && r.Method == http.MethodPut:
		var body struct {
			Current  string `json:"current"`
			Password string `json:"password"`
		}
		if !decodeJSONUpTo(w, r, &body, 4<<10) {
			return
		}
		if err := g.SetPassword(body.Current, body.Password); err != nil {
			refuseMaster(w, err)
			return
		}
		writeJSON(w, g.Status())
	case sub == "" && r.Method == http.MethodDelete:
		var body struct {
			Current string `json:"current"`
		}
		if !decodeJSONUpTo(w, r, &body, 4<<10) {
			return
		}
		if err := g.Remove(body.Current); err != nil {
			refuseMaster(w, err)
			return
		}
		writeJSON(w, g.Status())
	case sub == "/lockafter" && r.Method == http.MethodPut:
		var body struct {
			Minutes int `json:"minutes"`
		}
		if !decodeJSONUpTo(w, r, &body, 1<<10) {
			return
		}
		if err := g.SetLockAfter(time.Duration(body.Minutes) * time.Minute); err != nil {
			writeRefusal(w, http.StatusBadRequest, "lockAfterRange", err.Error(), nil)
			return
		}
		writeJSON(w, g.Status())
	default:
		http.NotFound(w, r)
	}
}

func refuseMaster(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, masterkey.ErrWrongPassword):
		writeRefusal(w, http.StatusForbidden, "masterWrong", err.Error(), nil)
	case errors.Is(err, masterkey.ErrTooShort):
		writeRefusal(w, http.StatusBadRequest, "masterTooShort", err.Error(), nil)
	case errors.Is(err, masterkey.ErrKeyFromEnv):
		writeRefusal(w, http.StatusConflict, "masterKeyFromEnv", err.Error(), nil)
	case errors.Is(err, masterkey.ErrNoStore):
		writeRefusal(w, http.StatusConflict, "masterNoStore", err.Error(), nil)
	case errors.Is(err, masterkey.ErrNotSet):
		writeRefusal(w, http.StatusConflict, "masterNotSet", err.Error(), nil)
	case errors.Is(err, masterkey.ErrDamaged):
		log.Printf("master password: %v", err)
		writeRefusal(w, http.StatusInternalServerError, "masterDamaged", err.Error(), nil)
	default:
		log.Printf("master password: %v", err)
		writeRefusal(w, http.StatusInternalServerError, "masterFailed", err.Error(), nil)
	}
}
