package hosterauth

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	jdresolver "github.com/junkerderprovinz/knightloader/internal/resolver/jd"
)

func TestPlanRemovesASecondJDAccountForAWantedHost(t *testing.T) {
	desired := []DesiredLogin{{Host: "rapidgator.net", Username: "u", Password: "p"}}
	actual := []jdAccount{
		{UUID: 1, Hostname: "rapidgator.net", InfoMap: &jdAccountInfo{Username: "old", Valid: true}},
		{UUID: 2, Hostname: "rapidgator.net", InfoMap: &jdAccountInfo{Username: "u", Valid: true}},
	}
	p := plan(desired, actual, map[string]time.Time{}, time.Now())
	if !slices.Equal(p.Remove, []int64{1}) || len(p.Add) != 0 {
		t.Errorf("remove %v, add %+v, want only the account under another username gone", p.Remove, p.Add)
	}

	desired[0].sum, desired[0].pushed = "new", "old"
	p = plan(desired, actual, map[string]time.Time{}, time.Now())
	slices.Sort(p.Remove)
	if !slices.Equal(p.Remove, []int64{1, 2}) || len(p.Add) != 1 {
		t.Errorf("remove %v, add %+v, want both accounts replaced by the stored login", p.Remove, p.Add)
	}
}

// failingRemoveJD is a fakeJD whose removals fail.
type failingRemoveJD struct{ *fakeJD }

func (f failingRemoveJD) removeAccounts(context.Context, []int64) error {
	return errors.New("JD answered 500")
}

func TestAReplacedLoginWaitsWhileJDKeepsTheOldOne(t *testing.T) {
	fake := &fakeJD{accounts: []jdAccount{{UUID: 1, Hostname: "rapidgator.net", InfoMap: &jdAccountInfo{Username: "old", Valid: true}}}}
	r, store := newTestReconciler(t, failingRemoveJD{fake})
	t.Cleanup(func() { jdresolver.SetHostActive("rapidgator.net", false) })
	if err := store.Set("rapidgator.net", accounts.Credential{Username: "new", Password: "p"}); err != nil {
		t.Fatal(err)
	}

	if _, err := r.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fake.added) != 0 {
		t.Errorf("JD was given %+v beside the account it could not remove", fake.added)
	}
}

// slowJD is a fakeJD that is safe to share and, having listed its accounts,
// waits a while for a second pass to list them as well.
type slowJD struct {
	mu sync.Mutex
	*fakeJD
	asked chan struct{}
}

func (s *slowJD) queryAccounts(ctx context.Context) ([]jdAccount, error) {
	s.mu.Lock()
	list, err := s.fakeJD.queryAccounts(ctx)
	s.mu.Unlock()
	select {
	case s.asked <- struct{}{}:
	case <-s.asked:
	case <-time.After(200 * time.Millisecond):
	}
	return list, err
}

func (s *slowJD) addAccount(ctx context.Context, hoster, username, password string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fakeJD.addAccount(ctx, hoster, username, password)
}

func (s *slowJD) removeAccounts(ctx context.Context, ids []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fakeJD.removeAccounts(ctx, ids)
}

func TestPassesThatOverlapAddALoginOnce(t *testing.T) {
	fake := &slowJD{fakeJD: &fakeJD{}, asked: make(chan struct{})}
	r, store := newTestReconciler(t, fake)
	t.Cleanup(func() { jdresolver.SetHostActive("rapidgator.net", false) })
	if err := store.Set("rapidgator.net", accounts.Credential{Username: "u", Password: "p"}); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := r.Reconcile(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.added) != 1 {
		t.Errorf("JD was given the login %d times, want once", len(fake.added))
	}
}

func TestAPasswordChangeJDCouldNotTakeYetIsSentOnTheNextPass(t *testing.T) {
	fake := &fakeJD{}
	r, store := newTestReconciler(t, fake)
	t.Cleanup(func() { jdresolver.SetHostActive("rapidgator.net", false) })
	if err := store.Set("rapidgator.net", accounts.Credential{Username: "u", Password: "old"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("rapidgator.net", accounts.Credential{Username: "u", Password: "new"}); err != nil {
		t.Fatal(err)
	}

	r.newJD = func(string) jdAccounts { return failingRemoveJD{fake} }
	if _, err := r.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.newJD = func(string) jdAccounts { return fake }
	if _, err := r.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(fake.added); n != 2 || fake.added[1].Password != "new" {
		t.Errorf("JD was given %+v, want the new password once JD let go of the old one", fake.added)
	}
}
