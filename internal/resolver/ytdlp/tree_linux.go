package ytdlp

import "syscall"

// tieToParent has the kernel end yt-dlp when KnightLoader dies, so a crash
// leaves no yt-dlp writing into the download folder.
func tieToParent(attr *syscall.SysProcAttr) {
	attr.Pdeathsig = syscall.SIGKILL
}
