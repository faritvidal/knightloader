package ytdlp

import (
	"io/fs"
	"syscall"
	"time"
)

// createdAt is when the file was made or last written, whichever is later.
// Windows gives a file the creation time of one of its name deleted seconds
// before.
func createdAt(fi fs.FileInfo) time.Time {
	made := time.Unix(0, fi.Sys().(*syscall.Win32FileAttributeData).CreationTime.Nanoseconds())
	if wrote := fi.ModTime(); wrote.After(made) {
		return wrote
	}
	return made
}
