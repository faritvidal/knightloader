package masterkey

import (
	"context"
	"crypto/subtle"
	"errors"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

var (
	// ErrTooShort is a new password under MinPassword characters.
	ErrTooShort = errors.New("the master password needs at least 8 characters")
	// ErrKeyFromEnv is a change asked of an install whose key comes from
	// KL_APP_KEY, which no password can wrap.
	ErrKeyFromEnv = errors.New("the encryption key comes from " + appkey.EnvVar + ", so there is no master password to set")
	// ErrNoStore is a removal on a computer without a credential store to
	// hand the key back to.
	ErrNoStore = errors.New("this computer has no credential store to keep the key in without a master password")
	// ErrNotSet is a change or removal with no master password set.
	ErrNotSet = errors.New("no master password is set")
)

// KeyStore is the operating system's credential store, where the key lives
// while no master password is set.
type KeyStore interface {
	Set(key *appkey.Key) error
	Delete() error
}

// MaxLockAfter bounds the idle time an owner can choose.
const MaxLockAfter = 24 * time.Hour

// idleCheck is how often Run looks at the idle time.
const idleCheck = 10 * time.Second

// Status is what the interface shows of the master password.
type Status struct {
	// Available is false where a password cannot be set: KL_APP_KEY.
	Available bool `json:"available"`
	Set       bool `json:"set"`
	Locked    bool `json:"locked"`
	LockAfter int  `json:"lockAfterMinutes"`
	// Restart is a password set over no key, which seals the data folder
	// only from the next start.
	Restart     bool `json:"restart"`
	MinPassword int  `json:"minPassword"`
}

// Guard holds the master password's state for one data folder: whether the
// window is locked, how long it may stay idle, and the changes to the
// password.
type Guard struct {
	dir   string
	store KeyStore
	now   func() time.Time

	// tries runs one key derivation at a time, so a burst of attempts can
	// neither guess faster nor take 64 MiB each.
	tries sync.Mutex

	mu        sync.Mutex
	key       *appkey.Key
	fromEnv   bool
	locked    bool
	restart   bool
	lockAfter time.Duration
	last      time.Time
	changed   []func(locked bool)
	// boot takes the key at a start that waits for the password; the guard
	// then stays locked, since the process that unlocked has no app to show.
	boot func(*appkey.Key)
}

// AtStart is the guard of a start that waits for the password. boot gets the
// key once the right one is entered.
func AtStart(dir string, boot func(*appkey.Key)) *Guard {
	return &Guard{dir: dir, now: time.Now, locked: true, lockAfter: LockAfter(dir), boot: boot}
}

// Running is the guard of an app that runs with key, which is nil without
// one. store is nil on a computer without a credential store. A credential
// store still holding the key the folder wraps is emptied: that is what is
// left of a password set while the store could not be reached.
func Running(dir string, key *appkey.Key, store KeyStore, fromEnv bool) *Guard {
	g := &Guard{dir: dir, store: store, now: time.Now, key: key, fromEnv: fromEnv, lockAfter: LockAfter(dir)}
	g.last = g.now()
	if Exists(dir) && store != nil && Belongs(dir, key) {
		_ = store.Delete()
	}
	return g
}

// OnChange calls f whenever the window locks or unlocks.
func (g *Guard) OnChange(f func(locked bool)) {
	g.mu.Lock()
	g.changed = append(g.changed, f)
	g.mu.Unlock()
}

func (g *Guard) setLocked(locked bool) {
	g.mu.Lock()
	if g.locked == locked {
		g.mu.Unlock()
		return
	}
	g.locked = locked
	g.last = g.now()
	changed := append([]func(bool){}, g.changed...)
	g.mu.Unlock()
	for _, f := range changed {
		f(locked)
	}
}

// Status reports the state for the interface.
func (g *Guard) Status() Status {
	g.mu.Lock()
	defer g.mu.Unlock()
	return Status{
		Available:   !g.fromEnv,
		Set:         Exists(g.dir),
		Locked:      g.locked,
		LockAfter:   int(g.lockAfter / time.Minute),
		Restart:     g.restart,
		MinPassword: MinPassword,
	}
}

// Locked reports whether the window is locked.
func (g *Guard) Locked() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.locked
}

// Lock locks the window. Without a master password there is nothing to
// unlock it with, so it stays open.
func (g *Guard) Lock() {
	if Exists(g.dir) {
		g.setLocked(true)
	}
}

// Touch notes that somebody used the window.
func (g *Guard) Touch() {
	g.mu.Lock()
	g.last = g.now()
	g.mu.Unlock()
}

// Unlock checks password and unlocks the window, or at a waiting start
// hands the key to the boot.
func (g *Guard) Unlock(password string) error {
	g.tries.Lock()
	defer g.tries.Unlock()
	key, err := Open(g.dir, password)
	if err != nil {
		return err
	}
	g.mu.Lock()
	boot, running := g.boot, g.key
	g.mu.Unlock()
	if boot != nil {
		boot(key)
		return nil
	}
	if running == nil || subtle.ConstantTimeCompare([]byte(key.Hex()), []byte(running.Hex())) != 1 {
		return ErrWrongPassword
	}
	g.setLocked(false)
	return nil
}

// SetPassword sets the master password, or changes it when one is set and
// current opens it. The first one takes the key out of the credential store;
// on an install without a key it makes one, which seals the data folder from
// the next start.
func (g *Guard) SetPassword(current, password string) error {
	if g.fromEnv {
		return ErrKeyFromEnv
	}
	if len([]rune(password)) < MinPassword {
		return ErrTooShort
	}
	g.tries.Lock()
	defer g.tries.Unlock()
	if Exists(g.dir) {
		key, err := Open(g.dir, current)
		if err != nil {
			return err
		}
		return Wrap(g.dir, password, key, LockAfter(g.dir))
	}
	g.mu.Lock()
	key, lockAfter := g.key, g.lockAfter
	g.mu.Unlock()
	fresh := key == nil
	if fresh {
		var err error
		if key, err = appkey.Generate(); err != nil {
			return err
		}
	}
	if err := Wrap(g.dir, password, key, lockAfter); err != nil {
		return err
	}
	g.mu.Lock()
	g.key, g.restart, g.last = key, fresh, g.now()
	g.mu.Unlock()
	// Plain copies of the files from before the key would outlast the
	// password by up to a week.
	err := appkey.RemoveCopies(g.dir)
	if !fresh && g.store != nil {
		err = errors.Join(err, g.store.Delete())
	}
	return err
}

// Remove takes the master password away once current opens it, and puts the
// key back into the credential store.
func (g *Guard) Remove(current string) error {
	if !Exists(g.dir) {
		return ErrNotSet
	}
	g.tries.Lock()
	defer g.tries.Unlock()
	key, err := Open(g.dir, current)
	if err != nil {
		return err
	}
	g.mu.Lock()
	restart := g.restart
	g.mu.Unlock()
	if restart {
		// The key was never used, so it goes with the password.
		g.mu.Lock()
		g.key, g.restart = nil, false
		g.mu.Unlock()
		return Remove(g.dir)
	}
	if g.store == nil {
		return ErrNoStore
	}
	// The store first: a crash in between leaves the password in force.
	if err := g.store.Set(key); err != nil {
		return err
	}
	return Remove(g.dir)
}

// SetLockAfter sets how long the window may stay idle; zero never locks.
func (g *Guard) SetLockAfter(d time.Duration) error {
	if d < 0 || d > MaxLockAfter {
		return errors.New("the idle time is out of range")
	}
	d = d.Truncate(time.Minute)
	if Exists(g.dir) {
		if err := SetLockAfter(g.dir, d); err != nil {
			return err
		}
	}
	g.mu.Lock()
	g.lockAfter = d
	g.mu.Unlock()
	return nil
}

// Run locks the window once it has been idle for the chosen time, until ctx
// ends.
func (g *Guard) Run(ctx context.Context) {
	t := time.NewTicker(idleCheck)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			g.lockIfIdle()
		}
	}
}

func (g *Guard) lockIfIdle() {
	g.mu.Lock()
	idle := !g.locked && g.lockAfter > 0 && g.now().Sub(g.last) >= g.lockAfter
	g.mu.Unlock()
	if idle {
		g.Lock()
	}
}
