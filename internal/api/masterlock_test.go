package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
)

func lockedDesktop(t *testing.T) (http.Handler, *masterkey.Guard) {
	t.Helper()
	dir := t.TempDir()
	key, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.NewWithKey(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	a.MasterLock = masterkey.Running(dir, key, nil, false)
	if err := a.MasterLock.SetPassword("", "long enough"); err != nil {
		t.Fatal(err)
	}
	return Handler(a), a.MasterLock
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestALockedDesktopRefusesTheAPIAndServesTheUnlock(t *testing.T) {
	h, g := lockedDesktop(t)
	if w := serve(h, httptest.NewRequest(http.MethodGet, "/api/tasks", nil)); w.Code != http.StatusOK {
		t.Fatalf("unlocked: GET /api/tasks = %d", w.Code)
	}
	g.Lock()
	w := serve(h, httptest.NewRequest(http.MethodGet, "/api/tasks", nil))
	if w.Code != http.StatusLocked || !strings.Contains(w.Body.String(), `"desktopLocked"`) {
		t.Fatalf("locked: GET /api/tasks = %d %s", w.Code, w.Body)
	}
	if w := serve(h, httptest.NewRequest(http.MethodGet, "/", nil)); w.Code != http.StatusOK {
		t.Fatalf("locked: the interface itself = %d; the unlock screen needs it", w.Code)
	}
	var st masterkey.Status
	w = serve(h, httptest.NewRequest(http.MethodGet, masterPath, nil))
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || !st.Locked || !st.Set {
		t.Fatalf("status = %s", w.Body)
	}
	for _, change := range []*http.Request{
		httptest.NewRequest(http.MethodPost, masterPath+"/lock", nil),
		httptest.NewRequest(http.MethodPut, masterPath, strings.NewReader(`{"current":"long enough","password":"another one"}`)),
		httptest.NewRequest(http.MethodDelete, masterPath, strings.NewReader(`{"current":"long enough"}`)),
	} {
		if w := serve(h, change); w.Code != http.StatusLocked {
			t.Fatalf("locked: %s %s = %d", change.Method, change.URL.Path, w.Code)
		}
	}
	w = serve(h, httptest.NewRequest(http.MethodPost, masterPath+"/unlock", strings.NewReader(`{"password":"wrong guess"}`)))
	if w.Code != http.StatusForbidden || !g.Locked() {
		t.Fatalf("a wrong password: %d, locked %v", w.Code, g.Locked())
	}
	w = serve(h, httptest.NewRequest(http.MethodPost, masterPath+"/unlock", strings.NewReader(`{"password":"long enough"}`)))
	if w.Code != http.StatusNoContent || g.Locked() {
		t.Fatalf("the right password: %d, locked %v", w.Code, g.Locked())
	}
}

func TestAPhoneSeesTheDesktopLockedAndCannotUnlockIt(t *testing.T) {
	h, g := lockedDesktop(t)
	g.Lock()
	w := serve(h, groupCall(http.MethodGet, "/api/tasks", ""))
	if w.Code != http.StatusLocked || !strings.Contains(w.Body.String(), `"desktopLocked"`) {
		t.Fatalf("a phone's call while locked = %d %s", w.Code, w.Body)
	}
	if w := serve(h, groupCall(http.MethodGet, "/", "")); w.Code != http.StatusLocked {
		t.Fatalf("a phone got the interface while locked: %d", w.Code)
	}
	w = serve(h, groupCall(http.MethodPost, masterPath+"/unlock", `{"password":"long enough"}`))
	if w.Code != http.StatusForbidden || !g.Locked() {
		t.Fatalf("a phone reached the unlock: %d, locked %v", w.Code, g.Locked())
	}
	g.Unlock("long enough")
	if w := serve(h, groupCall(http.MethodPost, masterPath+"/lockafter", `{"minutes":0}`)); w.Code != http.StatusForbidden {
		t.Fatalf("a phone changed the idle time: %d", w.Code)
	}
}

func TestAWaitingStartServesOnlyTheUnlock(t *testing.T) {
	dir := t.TempDir()
	key, _ := appkey.Generate()
	if err := masterkey.Wrap(dir, "long enough", key, masterkey.DefaultLockAfter); err != nil {
		t.Fatal(err)
	}
	var booted *appkey.Key
	h := LockedHandler(masterkey.AtStart(dir, func(k *appkey.Key) { booted = k }))
	if w := serve(h, httptest.NewRequest(http.MethodGet, "/api/settings", nil)); w.Code != http.StatusLocked {
		t.Fatalf("GET /api/settings before the unlock = %d", w.Code)
	}
	if w := serve(h, httptest.NewRequest(http.MethodGet, "/", nil)); w.Code != http.StatusOK {
		t.Fatalf("the interface before the unlock = %d", w.Code)
	}
	serve(h, httptest.NewRequest(http.MethodPost, masterPath+"/unlock", strings.NewReader(`{"password":"long enough"}`)))
	if booted == nil || booted.Hex() != key.Hex() {
		t.Fatal("the right password did not hand the key to the boot")
	}
}

func TestTheServerHasNoMasterPassword(t *testing.T) {
	srv, _ := testServer(t)
	defer srv.Close()
	r, err := http.Get(srv.URL + masterPath)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode == http.StatusOK && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		t.Fatal("the server answers the master password's routes")
	}
	r, err = http.Get(srv.URL + "/api/tasks")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/tasks on the server = %d", r.StatusCode)
	}
}
