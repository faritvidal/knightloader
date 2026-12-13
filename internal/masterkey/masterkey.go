// Package masterkey keeps the desktop app's app key wrapped with a master
// password. The key itself never changes with the password: a new password
// wraps the same key again, so nothing the key sealed is rewritten.
//
// The wrapped key lives in the data folder, so the folder and the password
// are all it takes to open the data on another computer, and the operating
// system's credential store holds no copy.
package masterkey

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
)

// FileName is the file in the data folder the wrapped key lives in.
const FileName = "master-key.json"

// The Argon2id cost of a new password: RFC 9106's recommendation for
// machines that cannot spare 2 GiB, 64 MiB over three passes.
const (
	argonMemory  = 64 * 1024
	argonTime    = 3
	argonThreads = 4
	saltLen      = 16
)

// A stored cost outside these bounds is refused, so a damaged file cannot
// make an unlock allocate gigabytes or spin for minutes.
const (
	maxMemory  = 1 << 20
	maxTime    = 16
	maxThreads = 64
)

// MinPassword is the shortest master password taken. The wrapped key sits in
// the data folder, where a copy can be guessed at offline.
const MinPassword = 8

// DefaultLockAfter is zero, so the window locks only on demand until the owner
// picks an idle time.
const DefaultLockAfter = 0

var (
	// ErrWrongPassword is a password that does not open the wrapped key.
	ErrWrongPassword = errors.New("the master password is not right")
	// ErrDamaged is a key file that cannot be read.
	ErrDamaged = errors.New("the master key file is damaged")
)

type stored struct {
	Version int    `json:"version"`
	KDF     string `json:"kdf"`
	Memory  uint32 `json:"memory"`
	Time    uint32 `json:"time"`
	Threads uint8  `json:"threads"`
	Salt    []byte `json:"salt"`
	// Sealed is the nonce followed by the AES-256-GCM sealed key.
	Sealed []byte `json:"sealed"`
	// KeyID names the wrapped key (appkey.Key.ID), so a start handed a key
	// can tell it is the one this folder belongs to.
	KeyID            string `json:"keyId"`
	LockAfterMinutes int    `json:"lockAfterMinutes"`
}

// Exists reports whether dir holds a wrapped key.
func Exists(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, FileName))
	return err == nil
}

func read(dir string) (stored, error) {
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		return stored{}, err
	}
	var s stored
	if err := json.Unmarshal(b, &s); err != nil || s.Version != 1 || s.KDF != "argon2id" ||
		s.Memory == 0 || s.Memory > maxMemory || s.Time == 0 || s.Time > maxTime ||
		s.Threads == 0 || s.Threads > maxThreads || len(s.Salt) < saltLen {
		return stored{}, ErrDamaged
	}
	return s, nil
}

func write(dir string, s stored) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return fsretry.Replace(filepath.Join(dir, FileName), b, 0o600)
}

// additionalData binds the sealed key to the cost and salt it was derived
// with and to this use.
func additionalData(s stored) []byte {
	return fmt.Appendf(nil, "knightloader:master-key:v%d:%s:%d:%d:%d:%x", s.Version, s.KDF, s.Memory, s.Time, s.Threads, s.Salt)
}

func aead(password string, s stored) (cipher.AEAD, error) {
	derived := argon2.IDKey([]byte(password), s.Salt, s.Time, s.Memory, s.Threads, 32)
	block, err := aes.NewCipher(derived)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Wrap writes key into dir sealed with password, under a fresh salt. The file
// is replaced in one step, so a crash leaves the old password or the new one.
func Wrap(dir, password string, key *appkey.Key, lockAfter time.Duration) error {
	s := stored{
		Version: 1, KDF: "argon2id", Memory: argonMemory, Time: argonTime, Threads: argonThreads,
		Salt: make([]byte, saltLen), KeyID: key.ID(), LockAfterMinutes: int(lockAfter / time.Minute),
	}
	if _, err := rand.Read(s.Salt); err != nil {
		return err
	}
	gcm, err := aead(password, s)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	s.Sealed = gcm.Seal(nonce, nonce, []byte(key.Hex()), additionalData(s))
	return write(dir, s)
}

// Open returns the key in dir that password unwraps.
func Open(dir, password string) (*appkey.Key, error) {
	s, err := read(dir)
	if err != nil {
		return nil, err
	}
	gcm, err := aead(password, s)
	if err != nil {
		return nil, err
	}
	n := gcm.NonceSize()
	if len(s.Sealed) < n {
		return nil, ErrDamaged
	}
	plain, err := gcm.Open(nil, s.Sealed[:n], s.Sealed[n:], additionalData(s))
	if err != nil {
		return nil, ErrWrongPassword
	}
	key, err := appkey.Parse(string(plain))
	if err != nil || key.ID() != s.KeyID {
		return nil, ErrDamaged
	}
	return key, nil
}

// Belongs reports whether key is the one wrapped in dir.
func Belongs(dir string, key *appkey.Key) bool {
	s, err := read(dir)
	return err == nil && key != nil && key.ID() == s.KeyID
}

// LockAfter is the idle time stored in dir, DefaultLockAfter without a file
// that says.
func LockAfter(dir string) time.Duration {
	s, err := read(dir)
	if err != nil {
		return DefaultLockAfter
	}
	return time.Duration(s.LockAfterMinutes) * time.Minute
}

// SetLockAfter stores the idle time in dir; zero never locks.
func SetLockAfter(dir string, d time.Duration) error {
	s, err := read(dir)
	if err != nil {
		return err
	}
	s.LockAfterMinutes = int(d / time.Minute)
	return write(dir, s)
}

// Remove deletes the wrapped key from dir.
func Remove(dir string) error {
	err := os.Remove(filepath.Join(dir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
