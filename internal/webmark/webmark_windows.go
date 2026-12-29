package webmark

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"syscall"
)

var mark = []byte("[ZoneTransfer]\r\nZoneId=3\r\n")

// streamOf is where the mark of the file at path lies. Windows leaves the dots
// and spaces at the end of a name out, but not in front of a stream.
func streamOf(path string) string {
	if full, err := syscall.FullPath(path); err == nil {
		path = full
	}
	return path + ":Zone.Identifier"
}

// Set marks the file at path. A drive that keeps no such mark, such as exFAT,
// leaves it without one, and the file keeps its modification time. A mark an
// archive brought along is replaced, since it can say anything.
func Set(path string) {
	// Writing a stream creates the file it belongs to. The open file cannot be
	// renamed or removed meanwhile, so none appears under a name just left.
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	stream := streamOf(path)
	if b, err := os.ReadFile(stream); err == nil && bytes.Equal(b, mark) {
		return
	}
	err = os.WriteFile(stream, mark, 0o666)
	// UnRAR restores the read-only attribute an archive asks for.
	if errors.Is(err, fs.ErrPermission) && info.Mode().Perm()&0o200 == 0 && os.Chmod(path, 0o666) == nil {
		defer os.Chmod(path, info.Mode().Perm())
		err = os.WriteFile(stream, mark, 0o666)
	}
	if err == nil {
		_ = os.Chtimes(path, info.ModTime(), info.ModTime())
	}
}

// Has reports whether the file at path carries the mark.
func Has(path string) bool {
	b, err := os.ReadFile(streamOf(path))
	return err == nil && bytes.Contains(b, []byte("ZoneId=3"))
}
