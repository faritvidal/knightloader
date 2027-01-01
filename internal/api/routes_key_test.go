package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/knightloader/internal/secret"
)

// boxedApp is an app whose key follows its passwords, as both binaries open
// it, and the box of that key.
func boxedApp(t *testing.T) (*app.App, *lockbox.Box) {
	t.Helper()
	dir := t.TempDir()
	box, err := lockbox.Open(dir, lockbox.Options{Machine: func() []string { return []string{"board"} }})
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.NewWithBox(dir, box)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.Close()
		sealed.Use(nil, false)
	})
	return a, box
}

func boxedServer(t *testing.T) (*httptest.Server, *app.App, *lockbox.Box) {
	t.Helper()
	requireContainerDeployment(t)
	a, box := boxedApp(t)
	srv := httptest.NewServer(Handler(a))
	t.Cleanup(srv.Close)
	return srv, a, box
}

func asDesktop(t *testing.T) {
	t.Helper()
	was := buildinfo.Deployment
	buildinfo.Deployment = "desktop"
	t.Cleanup(func() { buildinfo.Deployment = was })
}

func keyOn(t *testing.T, c *http.Client, base string) keyState {
	t.Helper()
	code, _, body := sendJSON(t, c, http.MethodGet, base+"/api/key", nil)
	var st keyState
	if err := json.Unmarshal(body, &st); code != http.StatusOK || err != nil {
		t.Fatalf("GET /api/key = %d %s", code, body)
	}
	return st
}

func TestThePasswordOfTheSignInEncryptsTheFolder(t *testing.T) {
	srv, a, box := boxedServer(t)
	if st := keyOn(t, http.DefaultClient, srv.URL); st != (keyState{Readable: true}) {
		t.Fatalf("without a password: %+v", st)
	}
	if code, refusal, _ := sendJSON(t, http.DefaultClient, http.MethodPost, srv.URL+"/api/key/codes", map[string]string{}); code != http.StatusConflict || refusal != "noPassword" {
		t.Errorf("codes without a password = %d %s", code, refusal)
	}

	setPassword(t, a, "first password")
	c, _ := signedIn(t, srv.URL, "first password")
	if st := keyOn(t, c, srv.URL); st != (keyState{Sealed: true, Password: true}) {
		t.Fatalf("with a password: %+v", st)
	}
	if accounts := box.Accounts(); len(accounts) != 1 || !box.Fits(accounts[0], "first password") {
		t.Error("the password does not open the key")
	}
	if code, refusal, _ := sendJSON(t, c, http.MethodPut, srv.URL+"/api/key/password", map[string]string{"password": "other"}); code != http.StatusConflict || refusal != "signInPassword" {
		t.Errorf("setting the desktop's password on a server = %d %s", code, refusal)
	}

	code, _, body := sendJSON(t, c, http.MethodPost, srv.URL+"/api/key/codes", map[string]string{})
	var out struct{ Codes []string }
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || len(out.Codes) != 5 {
		t.Fatalf("codes = %d %s", code, body)
	}
	if st := keyOn(t, c, srv.URL); st.Codes != 5 {
		t.Errorf("after making them there are %d codes", st.Codes)
	}
}

func TestAnOldPasswordEncryptsFromTheNextSignInOn(t *testing.T) {
	srv, a, box := boxedServer(t)
	setPassword(t, a, "first password")
	for _, account := range box.Accounts() {
		if err := box.RemovePassword(account); err != nil {
			t.Fatal(err)
		}
	}
	if keyStateOf(a).Sealed {
		t.Fatal("sealed without a password on the key")
	}
	c, _ := signedIn(t, srv.URL, "first password")
	if st := keyOn(t, c, srv.URL); !st.Sealed || !st.Password {
		t.Errorf("after the next sign-in: %+v", st)
	}
}

func TestTheDesktopChangesItsPasswordAndMakesCodesWithTheCurrentOne(t *testing.T) {
	a, box := boxedApp(t)
	a.MasterLock = masterkey.NewGuard(a.DataDir, box.AppPassword())
	asDesktop(t)
	srv := httptest.NewServer(Handler(a))
	defer srv.Close()
	put := func(current, next string) (int, string) {
		code, refusal, _ := sendJSON(t, http.DefaultClient, http.MethodPut, srv.URL+"/api/key/password",
			map[string]string{"current": current, "password": next})
		return code, refusal
	}
	if code, _ := put("", "first"); code != http.StatusOK {
		t.Fatalf("the first password = %d", code)
	}
	if code, refusal := put("wrong", "second"); code != http.StatusForbidden || refusal != "wrongPassword" {
		t.Errorf("a change with a wrong password = %d %s", code, refusal)
	}
	a.MasterLock.Lock()
	if code, refusal, _ := sendJSON(t, http.DefaultClient, http.MethodPost, srv.URL+"/api/key/codes", map[string]string{}); code != http.StatusLocked || refusal != "desktopLocked" {
		t.Errorf("codes from a locked window = %d %s", code, refusal)
	}
	if err := a.MasterLock.Unlock("first"); err != nil {
		t.Fatal(err)
	}
	codes := func(password string) (int, string, []string) {
		code, refusal, body := sendJSON(t, http.DefaultClient, http.MethodPost, srv.URL+"/api/key/codes", map[string]string{"password": password})
		var out struct {
			Codes []string `json:"codes"`
		}
		_ = json.Unmarshal(body, &out)
		return code, refusal, out.Codes
	}
	code, refusal, made := codes("first")
	if code != http.StatusOK || len(made) != 5 {
		t.Fatalf("codes with the password = %d %s, %d of them", code, refusal, len(made))
	}
	for name, guess := range map[string]string{"no password": "", "a recovery code": made[0]} {
		if code, refusal, _ := codes(guess); code != http.StatusForbidden || refusal != "wrongPassword" {
			t.Errorf("codes with %s = %d %s", name, code, refusal)
		}
	}
	if st := keyOn(t, http.DefaultClient, srv.URL); st != (keyState{Sealed: true, Codes: 5, OwnPassword: true, Password: true}) {
		t.Errorf("with a password: %+v", st)
	}
	if code, _ := put("first", ""); code != http.StatusOK {
		t.Errorf("removing the password = %d", code)
	}
	if st := keyOn(t, http.DefaultClient, srv.URL); st.Sealed || st.Password || st.Codes != 0 {
		t.Errorf("without a password again: %+v", st)
	}
}

func TestOneRecoveryCodeStandsInForThePhoneOrThePassword(t *testing.T) {
	srv, a, box := boxedServer(t)
	setPassword(t, a, "first password")
	c, _ := signedIn(t, srv.URL, "first password")
	code, _, body := sendJSON(t, c, http.MethodPost, srv.URL+"/api/key/codes", map[string]string{})
	var made struct{ Codes []string }
	if err := json.Unmarshal(body, &made); code != http.StatusOK || err != nil || len(made.Codes) != 5 {
		t.Fatalf("codes = %d %s", code, body)
	}

	session := signIn(t, a, "first password")
	var setup struct{ Secret string }
	if w := kitCall(t, a, http.MethodPost, "me/totp", session, map[string]string{}); w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &setup) != nil {
		t.Fatalf("me/totp = %d %s", w.Code, w.Body)
	}
	digits, err := secret.TOTPCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var on struct{ Codes []string }
	if w := kitCall(t, a, http.MethodPost, "me/totp/confirm", session, map[string]string{"code": digits}); w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &on) != nil {
		t.Fatalf("me/totp/confirm = %d %s", w.Code, w.Body)
	}
	if len(on.Codes) != 0 {
		t.Errorf("turning two-factor on made %d codes beside the five there are", len(on.Codes))
	}

	first := kitCall(t, a, http.MethodPost, "login", "", map[string]string{"password": "first password"})
	step := first.Result().Cookies()
	if first.Code != http.StatusOK || len(step) == 0 {
		t.Fatalf("login = %d %s, want the step for the second factor", first.Code, first.Body)
	}
	if w := kitCall(t, a, http.MethodPost, "login/totp", step[0].Name+"="+step[0].Value, map[string]string{"code": made.Codes[0]}); w.Code != http.StatusOK {
		t.Errorf("a recovery code in place of the phone = %d %s", w.Code, w.Body)
	}
	if left := box.State().Codes; left != 4 {
		t.Errorf("after signing in with one there are %d codes left, want 4", left)
	}

	reset := func(code string) int {
		return kitCall(t, a, http.MethodPost, "reset", "", map[string]string{"code": code, "password": "second password"}).Code
	}
	if code := reset(made.Codes[0]); code != http.StatusUnauthorized {
		t.Errorf("a reset with a used code = %d", code)
	}
	if code := reset(made.Codes[1]); code != http.StatusOK {
		t.Errorf("a reset with a recovery code = %d", code)
	}
	signIn(t, a, "second password")
	if left := box.State().Codes; left != 3 {
		t.Errorf("after the reset there are %d codes left, want 3", left)
	}
}

func TestNewCodesForASessionThatEndedMeanwhileCountForNobody(t *testing.T) {
	_, a, box := boxedServer(t)
	setPassword(t, a, "first password")
	if codes, err := newRecoveryCodes(t.Context(), a, func() bool { return false }); !errors.Is(err, errStale) || codes != nil {
		t.Errorf("got %d codes and %v, want errStale", len(codes), err)
	}
	if left := box.State().Codes; left != 0 {
		t.Errorf("%d codes count", left)
	}
}
