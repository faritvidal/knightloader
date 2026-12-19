package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
)

// LockFile is the file in the data directory that keeps the password the
// automatic backups are locked with. It is not among StateFiles, so no backup
// carries it and no restore replaces it.
//
// With an app key the password is sealed with it. Without one it is kept as
// it is, readable by this account alone: the data directory then holds every
// other secret in a form whoever reads it can open, the credential key beside
// the accounts it seals included, and a key derived from anything in it would
// hide nothing from that reader.
const LockFile = "backup-lock.json"

const lockPurpose = "backup-lock"

// lockFile is what LockFile holds.
type lockFile struct {
	Password string `json:"password"`
}

// Lock is the password the automatic backups are locked with. It is read from
// LockFile on every use, so a backup always takes the one saved last.
type Lock struct {
	path string
	key  *appkey.Key
	mu   sync.Mutex
}

// OpenLock is the lock kept in dir, sealed with key when it is not nil.
func OpenLock(dir string, key *appkey.Key) *Lock {
	return &Lock{path: filepath.Join(dir, LockFile), key: key}
}

// On reports whether a password is set, whether or not it opens.
func (l *Lock) On() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	stored, err := l.read()
	return err != nil || stored != ""
}

// Password opens the password, which is empty when none is set. One kept in
// the clear is sealed on the spot once there is a key.
func (l *Lock) Password() (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	stored, err := l.read()
	if err != nil || stored == "" {
		return "", err
	}
	if !appkey.IsSealed(stored) {
		if l.key != nil {
			if err := l.write(stored); err != nil {
				return "", err
			}
		}
		return stored, nil
	}
	plain, err := l.key.OpenString(lockPurpose, stored)
	if err != nil {
		return "", fmt.Errorf("the backup password in %s does not open: %w", l.path, err)
	}
	return plain, nil
}

// Set keeps password. An empty one removes the file and with it the lock.
func (l *Lock) Set(password string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if password == "" {
		if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("could not remove the backup password: %w", err)
		}
		return nil
	}
	return l.write(password)
}

func (l *Lock) write(password string) error {
	stored := password
	if l.key != nil {
		var err error
		if stored, err = l.key.SealString(lockPurpose, password); err != nil {
			return fmt.Errorf("could not seal the backup password: %w", err)
		}
	}
	body, err := json.MarshalIndent(lockFile{Password: stored}, "", "  ")
	if err != nil {
		return err
	}
	if err := fsretry.Replace(l.path, append(body, '\n'), 0o600); err != nil {
		return fmt.Errorf("could not write the backup password: %w", err)
	}
	return nil
}

func (l *Lock) read() (string, error) {
	body, err := os.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("could not read %s: %w", l.path, err)
	}
	var f lockFile
	if err := json.Unmarshal(body, &f); err != nil {
		return "", fmt.Errorf("%s is damaged: %w", l.path, err)
	}
	return f.Password, nil
}
