package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/signin"
	"github.com/junkerderprovinz/parleyport/kit/signin/sqlstore"
)

func signInStore(t *testing.T, s *Store) *sqlstore.Store {
	t.Helper()
	docs, err := sqlstore.New(context.Background(), s.DB(), SignInTable)
	if err != nil {
		t.Fatal(err)
	}
	return docs
}

func TestARestoreCanKeepTheSignInItReplaces(t *testing.T) {
	dir := t.TempDir()
	live, err := Open(filepath.Join(dir, "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := signInStore(t, live).Apply(ctx, signin.Doc{Kind: "account", ID: "owner", Data: []byte(`{"id":"owner","password":"x"}`)}); err != nil {
		t.Fatal(err)
	}
	if ok, err := live.SignInHasPassword(); err != nil || !ok {
		t.Fatalf("SignInHasPassword = %v, %v, want a password", ok, err)
	}
	defer live.Close()

	restored, err := Open(filepath.Join(dir, "restored.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if ok, err := restored.SignInHasPassword(); err != nil || ok {
		t.Fatalf("a database without the sign-in has a password: %v, %v", ok, err)
	}
	if err := restored.ReplaceSignInFrom(live.DB()); err != nil {
		t.Fatal(err)
	}
	if ok, err := restored.SignInHasPassword(); err != nil || !ok {
		t.Fatalf("after ReplaceSignInFrom: %v, %v, want the live password", ok, err)
	}
	// The kit writes over a document it keeps, which needs the table's key.
	if err := signInStore(t, restored).Apply(ctx, signin.Doc{Kind: "account", ID: "owner", Data: []byte(`{"id":"owner"}`)}); err != nil {
		t.Fatal(err)
	}
	if ok, _ := restored.SignInHasPassword(); ok {
		t.Error("the document was added twice instead of replaced")
	}
	if err := restored.DropSignIn(); err != nil {
		t.Fatal(err)
	}
	if ok, err := hasSignIn(restored.db.DB); err != nil || ok {
		t.Errorf("after DropSignIn the table is still there: %v, %v", ok, err)
	}
}

func TestASignInFromABackupComesWithoutItsPasskeysAndSessions(t *testing.T) {
	s := openAt(t, filepath.Join(t.TempDir(), "restored.db"), newKey(t))
	defer s.Close()
	docs := signInStore(t, s)
	for _, kind := range []string{"account", "session", "passkey", "token"} {
		if err := docs.Apply(context.Background(), signin.Doc{Kind: kind, ID: "1", Data: []byte(`{}`)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DropPasskeysAndSessions(); err != nil {
		t.Fatal(err)
	}
	var left string
	if err := s.DB().QueryRow(`SELECT group_concat(kind) FROM (SELECT kind FROM ` + SignInTable + ` ORDER BY kind)`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != "account,token" {
		t.Errorf("the sign-in keeps %s, want the account and the token", left)
	}
}

func TestTheSignInIsSwitchedOnAndKeepsItsOtherSwitch(t *testing.T) {
	s := openAt(t, filepath.Join(t.TempDir(), "restored.db"), newKey(t))
	defer s.Close()
	if off, err := SignInOffIn(s.DB()); err != nil || off {
		t.Fatalf("a database without the sign-in has it off: %v, %v", off, err)
	}
	docs := signInStore(t, s)
	if err := docs.Apply(context.Background(), signin.Doc{Kind: "meta", ID: "settings", Data: []byte(`{"noQuestion":true,"noSignIn":true}`)}); err != nil {
		t.Fatal(err)
	}
	if off, err := SignInOffIn(s.DB()); err != nil || !off {
		t.Fatalf("SignInOffIn = %v, %v, want it off", off, err)
	}
	if err := s.SwitchSignInOn(); err != nil {
		t.Fatal(err)
	}
	if b, err := docs.Get(context.Background(), "meta", "settings"); err != nil || string(b) != `{"noQuestion":true}` {
		t.Errorf("the switches read %s, %v", b, err)
	}
}
