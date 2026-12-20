package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
)

// The app key lives in the operating system's credential store (Windows
// Credential Manager, the macOS Keychain, the Secret Service on Linux) under
// this service and account, since a desktop has no template to pass
// KL_APP_KEY in. The variable still wins when it is set, which is how the
// data folder is opened on another machine. The test build names the service
// after its own product, so it never opens a real installation's data.
var keyringService = "KnightLoader"

const keyringUser = "app-key"

// keyStore is the part of go-keyring loadAppKey uses, so a test can stand in
// for the operating system's store.
type keyStore interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

type osKeyStore struct{}

func (osKeyStore) Get(service, user string) (string, error) { return keyring.Get(service, user) }
func (osKeyStore) Set(service, user, secret string) error   { return keyring.Set(service, user, secret) }
func (osKeyStore) Delete(service, user string) error        { return keyring.Delete(service, user) }

// errNeedsPassword is a data folder whose key is wrapped with a master
// password, which only the person at the window can give.
var errNeedsPassword = errors.New("the data folder is locked with a master password")

// loadAppKey returns the key for dataDir, making one on the first start. A
// machine without a usable credential store runs without a key. A new key is never made over a data folder that is
// already sealed, because it could not open it; the start then stops with
// the reason instead.
func loadAppKey(store keyStore, dataDir string) (*appkey.Key, error) {
	if k, err := appkey.FromEnv(); err != nil || k != nil {
		return k, err
	}
	if masterkey.Exists(dataDir) {
		return nil, errNeedsPassword
	}
	v, err := store.Get(keyringService, keyringUser)
	if err == nil {
		return appkey.Parse(v)
	}
	if !errors.Is(err, keyring.ErrNotFound) {
		log.Printf("encryption key: the credential store cannot be read (%v); secrets in %s stay as they are", err, dataDir)
		return nil, nil
	}
	for _, name := range []string{auth.FileName, access.KeyFile} {
		if b, err := os.ReadFile(filepath.Join(dataDir, name)); err == nil && appkey.IsSealed(strings.TrimSpace(string(b))) {
			return nil, nil
		}
	}
	k, err := appkey.Generate()
	if err != nil {
		return nil, err
	}
	if err := store.Set(keyringService, keyringUser, k.Hex()); err != nil {
		log.Printf("encryption key: the credential store refused a new key (%v); secrets in %s stay as they are", err, dataDir)
		return nil, nil
	}
	return k, nil
}

// credentialStore is the credential store as the master password uses it,
// or nil when it cannot be read: a key handed back there would be lost.
func credentialStore(store keyStore) masterkey.KeyStore {
	if _, err := store.Get(keyringService, keyringUser); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return storeAdapter{store}
}

type storeAdapter struct{ store keyStore }

func (s storeAdapter) Set(k *appkey.Key) error {
	return s.store.Set(keyringService, keyringUser, k.Hex())
}

func (s storeAdapter) Delete() error {
	if err := s.store.Delete(keyringService, keyringUser); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
