package mediatools

import (
	"errors"
	"io/fs"
	"os"
)

// RemoveYtdlp deletes the fetched yt-dlp and what is recorded about it.
func RemoveYtdlp(dataDir string) error {
	return removeFetched(recordPath(dataDir), BinaryPath(dataDir))
}

// RemoveFFmpeg deletes the fetched ffmpeg and ffprobe and their record.
func RemoveFFmpeg(dataDir string) error {
	return removeFetched(ffmpegRecordPath(dataDir), FFmpegPath(dataDir), FFprobePath(dataDir))
}

// RemoveDeno deletes the fetched Deno and its record.
func RemoveDeno(dataDir string) error {
	return removeFetched(denoRecordPath(dataDir), DenoPath(dataDir))
}

// removeFetched leaves the record in place while a program is, since Windows
// does not delete one that is running.
func removeFetched(record string, programs ...string) error {
	var paths []string
	for _, p := range programs {
		paths = append(paths, p, p+".old")
	}
	for _, p := range append(paths, record) {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
