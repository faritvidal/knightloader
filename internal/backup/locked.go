package backup

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"filippo.io/age"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

// lockMagic starts an archive locked with a password. It is age's own header,
// so the age tool opens such a file too, and the zip inside is the archive.
var lockMagic = []byte("age-encryption.org/v1\n")

// LockedExt is the file extension of a locked archive.
const LockedExt = ".age"

// lockWork is the scrypt work factor a lock is made with, and maxLockWork the
// highest one an upload may name. Each step doubles the memory as well as the
// time, and an upload names its own.
const (
	lockWork    = 16
	maxLockWork = 18
)

// lockSaltLen is the length of age's scrypt salt.
const lockSaltLen = 16

// maxLockHeader bounds how far into an upload the header is looked for.
const maxLockHeader = 4 << 10

var (
	// ErrLocked is a locked archive uploaded without a password.
	ErrLocked = errors.New("this backup is locked with a password; enter it to restore the backup")
	// ErrLockPassword is a locked archive the password given does not open.
	ErrLockPassword = errors.New("this password does not open the backup")
	// ErrLockRefused is a lock this build does not try to open.
	ErrLockRefused = errors.New("this backup is locked in a way KnightLoader does not open")
)

// LockArchive encrypts a whole archive with password, through age's scrypt
// recipient.
func LockArchive(archive []byte, password string) ([]byte, error) {
	to, err := age.NewScryptRecipient(password)
	if err != nil {
		return nil, err
	}
	to.SetWorkFactor(lockWork)
	var out bytes.Buffer
	w, err := age.Encrypt(&out, to)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(archive); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// IsLocked reports whether upload is an archive locked with a password.
func IsLocked(upload []byte) bool {
	return bytes.HasPrefix(upload, lockMagic)
}

// Open returns the archive inside an upload: unlocked with password when it
// is locked, unsealed with one of keys when it is sealed (see Unseal), and as
// it is otherwise.
func Open(upload []byte, password string, keys ...*appkey.Key) ([]byte, error) {
	if !IsLocked(upload) {
		return Unseal(upload, keys...)
	}
	if err := checkLock(upload); err != nil {
		return nil, err
	}
	if password == "" {
		return nil, ErrLocked
	}
	id, err := age.NewScryptIdentity(password)
	if err != nil {
		return nil, err
	}
	id.SetMaxWorkFactor(maxLockWork)
	r, err := age.Decrypt(bytes.NewReader(upload), id)
	if err != nil {
		var wrong *age.NoIdentityMatchError
		if errors.As(err, &wrong) {
			return nil, ErrLockPassword
		}
		return nil, fmt.Errorf("this backup's lock is damaged: %w", err)
	}
	archive, err := io.ReadAll(io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("this backup's lock is damaged: %w", err)
	}
	if len(archive) > MaxUploadBytes {
		return nil, fmt.Errorf("a backup over %d bytes is refused", MaxUploadBytes)
	}
	return archive, nil
}

// checkLock reads the header of a locked upload and refuses anything but the
// one scrypt stanza LockArchive writes, with a work factor of at most
// maxLockWork, before age derives a key from it. The work factor is the
// upload's to name, and age would spend seconds and gigabytes on a large one.
func checkLock(upload []byte) error {
	header := upload[len(lockMagic):min(len(upload), maxLockHeader)]
	stanzas := 0
	for {
		line, rest, ok := bytes.Cut(header, []byte("\n"))
		if !ok {
			return fmt.Errorf("%w: its header has no end", ErrLockRefused)
		}
		header = rest
		if bytes.HasPrefix(line, []byte("---")) {
			break
		}
		if !bytes.HasPrefix(line, []byte("-> ")) {
			continue
		}
		stanzas++
		if err := checkStanza(strings.Split(string(line[len("-> "):]), " ")); err != nil {
			return err
		}
	}
	if stanzas != 1 {
		return fmt.Errorf("%w: it names %d locks rather than one password", ErrLockRefused, stanzas)
	}
	return nil
}

// checkStanza checks the arguments of one stanza: scrypt, a salt and a work
// factor written as age writes them.
func checkStanza(args []string) error {
	if args[0] != "scrypt" {
		return fmt.Errorf("%w: it is not locked with a password alone", ErrLockRefused)
	}
	if len(args) != 3 {
		return fmt.Errorf("%w: its password lock has %d values rather than a salt and a work factor", ErrLockRefused, len(args)-1)
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(args[1])
	if err != nil || len(salt) != lockSaltLen {
		return fmt.Errorf("%w: its salt is not %d bytes", ErrLockRefused, lockSaltLen)
	}
	work := args[2]
	n, err := strconv.Atoi(work)
	if err != nil || n < 1 || strconv.Itoa(n) != work {
		return fmt.Errorf("%w: its work factor %q is not a number", ErrLockRefused, work)
	}
	if n > maxLockWork {
		return fmt.Errorf("%w: its work factor %d is above %d", ErrLockRefused, n, maxLockWork)
	}
	return nil
}
