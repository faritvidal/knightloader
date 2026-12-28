package app

import (
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
)

func TestALinksnappySessionIsKeptSealedForEveryClientOfItsLogin(t *testing.T) {
	a := newCrawlApp(t, false)
	login := accounts.Credential{Username: "amy", Password: "hunter2"}
	first := newDebridClient("linksnappy", login).(*debrid.Linksnappy)
	first.Sessions.KeepSession("amy", "hunter2", "lslogin=s1")

	later := newDebridClient("linksnappy", login).(*debrid.Linksnappy)
	if got := later.Sessions.Session("amy", "hunter2"); got != "lslogin=s1" {
		t.Errorf("a client built later found %q, want the session the first one kept", got)
	}
	if got := later.Sessions.Session("amy", "changed"); got != "" {
		t.Errorf("a changed password found %q, want no session", got)
	}
	for _, id := range a.Accounts.AccountIDs(hosterSessionService) {
		cred, _ := a.Accounts.GetCredential(hosterSessionService, id)
		if cred.Password != "" || strings.Contains(cred.Username+id, "hunter2") {
			t.Errorf("the kept session %q carries the password", id)
		}
	}
	if len(a.Accounts.AccountIDs(hosterSessionService)) != 1 {
		t.Errorf("kept %v, want the one session in the app's sealed store", a.Accounts.AccountIDs(hosterSessionService))
	}

	first.Sessions.KeepSession("amy", "hunter2", "")
	if got := later.Sessions.Session("amy", "hunter2"); got != "" {
		t.Errorf("a forgotten session still reads %q", got)
	}
}

func TestALinksnappySessionGoesWithItsAccount(t *testing.T) {
	for name, next := range map[string]accounts.Credential{
		"removed":                {},
		"with another user name": {Username: "ben", Password: "hunter2"},
		"with another password":  {Username: "amy", Password: "hunter3"},
	} {
		t.Run(name, func(t *testing.T) {
			a := newCrawlApp(t, false)
			login := accounts.Credential{Username: "amy", Password: "hunter2"}
			if err := a.SetAccountCredential("linksnappy", "", login); err != nil {
				t.Fatal(err)
			}
			linksnappySessions.KeepSession("amy", "hunter2", "lslogin=s1")
			if err := a.SetAccountCredential("linksnappy", "", login); err != nil {
				t.Fatal(err)
			}
			if linksnappySessions.Session("amy", "hunter2") == "" {
				t.Error("saving the same login again lost its session")
			}
			if err := a.SetAccountCredential("linksnappy", "", next); err != nil {
				t.Fatal(err)
			}
			if kept := a.Accounts.AccountIDs(hosterSessionService); len(kept) != 0 {
				t.Errorf("the session is still kept as %v", kept)
			}
		})
	}
}
