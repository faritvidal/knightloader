package backup

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

func TestALockedArchiveOpensOnlyWithItsPassword(t *testing.T) {
	archive := []byte("PK\x03\x04 settings.json router-secret")

	locked, err := LockArchive(archive, "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(locked, []byte("router-secret")) || !IsLocked(locked) {
		t.Fatal("the locked archive is readable without the password")
	}
	if got, err := Open(locked, "open sesame"); err != nil || !bytes.Equal(got, archive) {
		t.Fatalf("Open with the password = %q, %v", got, err)
	}
	if _, err := Open(locked, ""); !errors.Is(err, ErrLocked) {
		t.Errorf("Open without a password = %v, want ErrLocked", err)
	}
	if _, err := Open(locked, "open sesame!"); !errors.Is(err, ErrLockPassword) {
		t.Errorf("Open with another password = %v, want ErrLockPassword", err)
	}
}

func TestOpenTakesEveryOlderKindAsBefore(t *testing.T) {
	key, _ := appkey.Generate()
	archive := []byte("PK\x03\x04 settings.json")
	sealed, err := Seal(key, archive)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Open(sealed, "", key); err != nil || !bytes.Equal(got, archive) {
		t.Errorf("Open of a sealed archive = %q, %v", got, err)
	}
	if _, err := Open(sealed, "a password"); !errors.Is(err, ErrNeedsKey) {
		t.Errorf("Open of a sealed archive without its key = %v, want ErrNeedsKey", err)
	}
	if got, err := Open(archive, "a password"); err != nil || !bytes.Equal(got, archive) {
		t.Errorf("Open of a plain archive = %q, %v", got, err)
	}
}

// withStanza is a locked archive whose scrypt stanza line is replaced by the
// one fields make.
func withStanza(t *testing.T, fields ...string) []byte {
	t.Helper()
	locked, err := LockArchive([]byte("PK"), "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	head, rest, _ := bytes.Cut(locked, []byte("\n"))
	_, rest, _ = bytes.Cut(rest, []byte("\n"))
	line := strings.Join(append([]string{"->", "scrypt"}, fields...), " ")
	return append(append(append(head, '\n'), line+"\n"...), rest...)
}

func TestALockedArchiveUsesWorkFactorSixteen(t *testing.T) {
	locked, err := LockArchive([]byte("PK"), "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitN(string(locked), "\n", 3)
	fields := strings.Fields(lines[1])
	if len(fields) != 4 || fields[1] != "scrypt" || fields[3] != "16" {
		t.Errorf("the stanza is %q, want scrypt with work factor 16", lines[1])
	}
}

func TestTheStanzaIsCheckedBeforeAKeyIsDerived(t *testing.T) {
	salt := base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 16))
	for name, upload := range map[string][]byte{
		"work factor 19":         withStanza(t, salt, "19"),
		"work factor 40":         withStanza(t, salt, "40"),
		"no work factor":         withStanza(t, salt),
		"a word for a factor":    withStanza(t, salt, "sixteen"),
		"a signed factor":        withStanza(t, salt, "+16"),
		"a leading zero":         withStanza(t, salt, "016"),
		"a salt of 15 bytes":     withStanza(t, base64.RawStdEncoding.EncodeToString(make([]byte, 15)), "16"),
		"a salt of 17 bytes":     withStanza(t, base64.RawStdEncoding.EncodeToString(make([]byte, 17)), "16"),
		"a salt that is no salt": withStanza(t, "!!!!", "16"),
		"an extra argument":      withStanza(t, salt, "16", "16"),
		"no stanza":              []byte("age-encryption.org/v1\n--- AAAA\n"),
	} {
		_, err := Open(upload, "open sesame")
		if !errors.Is(err, ErrLockRefused) {
			t.Errorf("%s: Open = %v, want ErrLockRefused", name, err)
		}
	}
	// The limit itself still opens, as far as the password goes.
	if _, err := Open(withStanza(t, salt, "18"), "open sesame"); errors.Is(err, ErrLockRefused) {
		t.Errorf("work factor 18 is refused: %v", err)
	}
}

func TestASecondStanzaIsRefused(t *testing.T) {
	salt := base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 16))
	locked, err := LockArchive([]byte("PK"), "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	head, rest, _ := bytes.Cut(locked, []byte("\n"))
	upload := append(append(head, '\n'), "-> scrypt "+salt+" 30\nAAAA\n"...)
	upload = append(upload, rest...)
	if _, err := Open(upload, "open sesame"); !errors.Is(err, ErrLockRefused) {
		t.Errorf("Open = %v, want ErrLockRefused", err)
	}
}
