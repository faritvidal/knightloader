//go:build unix && !linux

package ytdlp

import "syscall"

func tieToParent(*syscall.SysProcAttr) {}
