package hosterauth

import (
	"context"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	jdresolver "github.com/junkerderprovinz/knightloader/internal/resolver/jd"
)

func TestALoginSavedUnderAnotherDomainOfTheHosterReplacesTheStoredOne(t *testing.T) {
	r, store := newTestReconciler(t, &fakeJD{})
	if err := r.SetLogin("rapidgator.net", "a", "pa"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetLogin("rg.to", "b", "pb"); err != nil {
		t.Fatal(err)
	}
	if hosts := store.Hosts(); !slices.Equal(hosts, []string{"rapidgator.net"}) {
		t.Fatalf("stored hosts %v, want the one login under rapidgator.net", hosts)
	}
	if cred, _ := store.Get("rapidgator.net"); cred.Username != "b" {
		t.Errorf("stored login %q, want the one saved last", cred.Username)
	}
}

func TestTwoStoredLoginsForOneHosterSettleOnOne(t *testing.T) {
	fake := &fakeJD{}
	r, store := newTestReconciler(t, fake)
	t.Cleanup(func() { jdresolver.SetHostActive("rapidgator.net", false) })
	for host, user := range map[string]string{"rapidgator.net": "a", "rg.to": "b"} {
		if err := store.Set(host, accounts.Credential{Username: user, Password: "p"}); err != nil {
			t.Fatal(err)
		}
	}

	for range 3 {
		if _, err := r.Reconcile(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(fake.added) != 1 || len(fake.removedIDs) != 0 {
		t.Errorf("JD was given %+v and lost %v, want one login added and kept", fake.added, fake.removedIDs)
	}
}
