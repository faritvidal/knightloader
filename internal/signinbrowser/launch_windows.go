package signinbrowser

import (
	"context"
	"fmt"
	"os"
	"syscall"

	"github.com/junkerderprovinz/knightloader/internal/nowindow"
)

// launch starts Chromium speaking DevTools over a pipe it inherits, which no
// other account on the machine can reach as it could a loopback port. Windows
// has no descriptors 3 and 4 to find it on, so the switch names the handles.
func launch(ctx context.Context, bin, _ string, args []string) (transport, func(), error) {
	toBrowser, ourEnd, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	fromBrowser, theirEnd, err := os.Pipe()
	if err != nil {
		toBrowser.Close()
		ourEnd.Close()
		return nil, nil, err
	}
	in, out := syscall.Handle(toBrowser.Fd()), syscall.Handle(theirEnd.Fd())
	// The desktop app has no console, and Windows would open one for a child
	// that asks.
	cmd := nowindow.CommandContext(ctx, bin, append(args, "--remote-debugging-pipe",
		fmt.Sprintf("--remote-debugging-io-pipes=%d,%d", in, out), "about:blank")...)
	cmd.SysProcAttr.AdditionalInheritedHandles = []syscall.Handle{in, out}
	if err := cmd.Start(); err != nil {
		for _, f := range []*os.File{toBrowser, ourEnd, fromBrowser, theirEnd} {
			f.Close()
		}
		return nil, nil, err
	}
	toBrowser.Close()
	theirEnd.Close()
	return newPipe(fromBrowser, ourEnd, fromBrowser), reaper(cmd), nil
}
