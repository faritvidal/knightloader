//go:build unix && !linux

package ytdlp

import (
	"io/fs"
	"syscall"
	"time"
)

// createdAt is when the file was last changed in any way, which nobody can set
// back. Its time of birth is not in what the system reports with it.
func createdAt(fi fs.FileInfo) time.Time {
	return time.Unix(fi.Sys().(*syscall.Stat_t).Ctimespec.Unix())
}
