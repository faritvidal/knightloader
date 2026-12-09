package extract

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The archives in testdata were made by 7-Zip from payload.bin and notes.txt
// below, stored first and notes.txt first:
//
//	7z a -t7z -mx=0 stored.7z
//	7z a -t7z -mx=5 -pSecret1 -mhe=off secret.7z
//	7z a -t7z -mx=0 -pSecret1 -mhe=off secret-stored.7z
//	7z a -t7z -mx=5 -pSecret1 -mhe=on secret-names.7z
func sevenZipPayload() map[string][]byte {
	bin := make([]byte, 4096)
	for i := range bin {
		bin[i] = byte((i * 7919) >> 5)
	}
	return map[string][]byte{
		"payload.bin": bin,
		"notes.txt":   []byte("Read me before you watch.\n"),
	}
}

// sevenZipCopy copies a testdata archive into a folder of its own, with change
// applied to its bytes, and returns the copy's path.
func sevenZipCopy(t *testing.T, name string, change func([]byte)) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(b)
	}
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func wantSevenZipPayload(t *testing.T, dir string) {
	t.Helper()
	for name, want := range sevenZipPayload() {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s does not hold what was packed", name)
		}
	}
}

func TestEncrypted7zIsOpenedWithThePasswordThatFits(t *testing.T) {
	for _, name := range []string{"secret.7z", "secret-stored.7z", "secret-names.7z"} {
		t.Run(name, func(t *testing.T) {
			p := sevenZipCopy(t, name, nil)
			res, err := ExtractWith(p, []string{"wrong", "Secret1"})
			if err != nil {
				t.Fatal(err)
			}
			if res.Files != 2 {
				t.Errorf("Files = %d, want 2", res.Files)
			}
			wantSevenZipPayload(t, res.Dir)
		})
	}
}

func TestEncrypted7zWithoutAFittingPasswordAsksForOne(t *testing.T) {
	for _, name := range []string{"secret.7z", "secret-stored.7z", "secret-names.7z"} {
		t.Run(name, func(t *testing.T) {
			_, err := ExtractWith(sevenZipCopy(t, name, nil), []string{"wrong"})
			if !errors.Is(err, ErrPasswordRequired) {
				t.Fatalf("err = %v, want ErrPasswordRequired", err)
			}
		})
	}
}

func TestA7zWhoseContentsFailTheirChecksumIsDamaged(t *testing.T) {
	// The contents start right behind the 32-byte signature header, and
	// notes.txt takes the first 26 of them.
	p := sevenZipCopy(t, "stored.7z", func(b []byte) { b[32+100] ^= 0xff })
	_, err := ExtractWith(p, []string{"Secret1"})
	if err == nil {
		t.Fatal("a damaged 7z unpacked without an error")
	}
	if !errors.Is(err, ErrDamaged) || errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("err = %v, want ErrDamaged", err)
	}
	if PartOf(err) != "stored.7z" {
		t.Errorf("PartOf = %q, want stored.7z", PartOf(err))
	}
}

func TestA7zWithADamagedHeaderIsDamagedRatherThanEncrypted(t *testing.T) {
	p := sevenZipCopy(t, "stored.7z", func(b []byte) { b[len(b)-1] ^= 0xff })
	_, err := ExtractWith(p, nil)
	if !errors.Is(err, ErrDamaged) || errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("err = %v, want ErrDamaged", err)
	}
}

func TestAnIntact7zUnpacks(t *testing.T) {
	res, err := Extract(sevenZipCopy(t, "stored.7z", nil))
	if err != nil {
		t.Fatal(err)
	}
	wantSevenZipPayload(t, res.Dir)
}

// earlierCopy puts file under the folder a 7z from testdata unpacks into, as a
// finished earlier extraction of it would have left it there, and returns the
// archive's path and the file's.
func earlierCopy(t *testing.T, name, file string, change func([]byte)) (archive, earlier string) {
	t.Helper()
	archive = sevenZipCopy(t, name, change)
	dir := destDir(archive)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	earlier = filepath.Join(dir, file)
	if err := os.WriteFile(earlier, []byte("the earlier extraction"), 0o600); err != nil {
		t.Fatal(err)
	}
	return archive, earlier
}

func TestAWrongPasswordLeavesAnEarlierExtractionAlone(t *testing.T) {
	arc, earlier := earlierCopy(t, "secret-stored.7z", "notes.txt", nil)
	_, err := Run(context.Background(), Request{Path: arc, Options: Options{Passwords: []string{"wrong"}}})
	if !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("err = %v, want ErrPasswordRequired", err)
	}
	if got, err := os.ReadFile(earlier); err != nil || string(got) != "the earlier extraction" {
		t.Fatalf("%s = %q, %v; want the earlier extraction kept", earlier, got, err)
	}
}

func TestADamagedArchiveLeavesAnEarlierExtractionAlone(t *testing.T) {
	arc, earlier := earlierCopy(t, "stored.7z", "payload.bin", func(b []byte) { b[32+100] ^= 0xff })
	if _, err := Run(context.Background(), Request{Path: arc}); !errors.Is(err, ErrDamaged) {
		t.Fatalf("err = %v, want ErrDamaged", err)
	}
	if got, err := os.ReadFile(earlier); err != nil || string(got) != "the earlier extraction" {
		t.Fatalf("%s = %q, %v; want the earlier extraction kept", earlier, got, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(earlier), "notes.txt")); err == nil {
		t.Error("the file the failed job created was left behind")
	}
}

func TestAReExtractionReplacesAnEarlierOne(t *testing.T) {
	arc, _ := earlierCopy(t, "stored.7z", "payload.bin", nil)
	out, err := Run(context.Background(), Request{Path: arc})
	if err != nil {
		t.Fatal(err)
	}
	wantSevenZipPayload(t, out.Dir)
	if left, _ := filepath.Glob(filepath.Join(out.Dir, ".*")); len(left) != 0 {
		t.Errorf("temporary files were left behind: %v", left)
	}
}
