package api

import (
	"encoding/hex"
	"testing"
	"time"

	kitfortress "github.com/junkerderprovinz/parleyport/kit/fortress"

	"github.com/junkerderprovinz/knightloader/internal/federation"
)

// The group on the phrase before a change dials the relay this instance
// serves for the members that have not followed yet, so the relay admits it
// as long as that phrase is kept.
func TestTheServedRelayAdmitsTheGroupOnThePhraseBeforeAChange(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	old := phraseGroup(t, a)
	next, _ := newWords(t)
	if err := keepNewPhrase(a, next, time.Now()); err != nil {
		t.Fatal(err)
	}
	if !servesKey(a, federation.Domain.GroupKey(next)) {
		t.Fatal("the relay turns away the group on the new phrase")
	}
	if !servesKey(a, federation.Domain.GroupKey(old)) {
		t.Error("the relay turns away the group on the phrase before the change")
	}

	forgetPreviousPhrase(a)
	if servesKey(a, federation.Domain.GroupKey(old)) {
		t.Error("the relay admits a phrase that is no longer kept")
	}
}

func TestTheServedRelayAdmitsTheFortressOnThePhraseBeforeAChange(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	old, _ := newWords(t)
	next, _ := newWords(t)
	if err := a.Accounts.Set(federation.FortressAccount, hex.EncodeToString(old)); err != nil {
		t.Fatal(err)
	}
	changing.Store(a, true)
	err := fortressKeeper{a}.Keep(next)
	changing.Delete(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{kitfortress.Domain.GroupKey(old), federation.Domain.GroupKey(old)} {
		if !servesKey(a, key) {
			t.Errorf("the relay turns away %s, a key of the fortress phrase before the change", key[:8])
		}
	}
}
