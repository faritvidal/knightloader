package signinbrowser

import (
	"context"

	"github.com/junkerderprovinz/knightloader/internal/browserhost"
)

// launchHosted is launch for a browser under an account of its own.
func launchHosted(ctx context.Context, h *browserhost.Host, profile string, args []string) (transport, func(), error) {
	r, w, stop, err := h.Launch(ctx, profile, append(args, "--remote-debugging-pipe", "about:blank"))
	if err != nil {
		return nil, nil, err
	}
	return newPipe(r, w, r), stop, nil
}
