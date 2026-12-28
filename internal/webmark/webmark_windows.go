package webmark

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
)

const stream = ":Zone.Identifier"

// Set marks the file at path. A drive that keeps no such mark, such as exFAT,
// leaves it without one, and the file keeps its modification time.
func Set(path string) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || Has(path) {
		return
	}
	mark := []byte("[ZoneTransfer]\r\nZoneId=3\r\n")
	err = os.WriteFile(path+stream, mark, 0o666)
	// UnRAR restores the read-only attribute an archive asks for.
	if errors.Is(err, fs.ErrPermission) && info.Mode().Perm()&0o200 == 0 && os.Chmod(path, 0o666) == nil {
		defer os.Chmod(path, info.Mode().Perm())
		err = os.WriteFile(path+stream, mark, 0o666)
	}
	if err == nil {
		_ = os.Chtimes(path, info.ModTime(), info.ModTime())
	}
}

// Has reports whether the file at path carries the mark.
func Has(path string) bool {
	b, err := os.ReadFile(path + stream)
	return err == nil && bytes.Contains(b, []byte("ZoneId=3"))
}
