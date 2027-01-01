//go:build !linux

package browserhost

import (
	"context"
	"errors"
	"os"
)

// Host is never running outside Linux.
type Host struct{}

var errLinuxOnly = errors.New("browserhost: only the container has a browser account")

func Start(string, string) error { return errLinuxOnly }

func Main([]string) error { return errLinuxOnly }

func (*Host) Dir() string { return "" }

func (*Host) Launch(context.Context, string, []string) (r, w *os.File, stop func(), err error) {
	return nil, nil, nil, errLinuxOnly
}

func (*Host) Clear(string) error { return errLinuxOnly }
