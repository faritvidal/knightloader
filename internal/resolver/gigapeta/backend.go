package gigapeta

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// Downloader is the byte-transfer backend the download link is handed to.
type Downloader = ownlogin.Downloader

// Status is what GigaPeta made of the stored login the last time it was
// asked.
type Status = ownlogin.Status

// Backend downloads GigaPeta files on the stored premium login: it reads the
// file page, asks for the download link with the session and hands the link
// to the engine.
type Backend struct {
	*ownlogin.Login
	*ownlogin.Tasks

	client   *Client
	onUpdate func(taskID string, u core.Update)
	// inspectPause spaces the pages one Inspect reads, so a long paste does
	// not look like a crawler to the site.
	inspectPause time.Duration
}

func NewBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	b := &Backend{client: c, onUpdate: onUpdate, inspectPause: 500 * time.Millisecond}
	// GigaPeta's sign-in has no second factor to send a code with.
	signIn := func(ctx context.Context, user, password, _ string) (string, ownlogin.Account, error) {
		return c.Login(ctx, user, password)
	}
	b.Login = ownlogin.NewLogin(ownlogin.Signer{
		Login: signIn, Account: c.Account, Reason: reason, None: ErrNoLogin,
		Expired: func(err error) bool { return errors.Is(err, errSignedOut) },
	})
	b.Tasks = ownlogin.NewTasks(b.Login, eng, onUpdate, ownlogin.Config{Name: "GigaPeta", Unlock: b.unlock, MaxConns: conns})
	return b
}

// unlock reads the file page without the login, then asks for the link on
// the session.
func (b *Backend) unlock(ctx context.Context, taskID, link string, _ func(time.Duration) error) (string, int64, error) {
	norm, ok := Normalize(link)
	if !ok {
		return "", 0, fmt.Errorf("gigapeta: %s is not a link to a file", link)
	}
	id := fileIDOf(norm)
	f, err := b.client.File(ctx, id)
	if err != nil {
		return "", 0, err
	}
	b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: f.Name, Size: f.Size})
	s, err := b.Session(ctx, false)
	if err != nil {
		return "", 0, err
	}
	if !s.Account.Premium {
		return "", 0, ErrNotPremium
	}
	direct, err := b.client.PremiumLink(ctx, id, s.Token)
	if errors.Is(err, errSignedOut) {
		if s, err = b.Session(ctx, true); err != nil {
			return "", 0, err
		}
		direct, err = b.client.PremiumLink(ctx, id, s.Token)
	}
	return direct, f.Size, err
}

// reason is the cause a failed download is reported with.
func reason(err error) core.Reason {
	var refused *LoginError
	switch {
	case errors.Is(err, ErrGone):
		return core.ReasonGone
	case errors.As(err, &refused), errors.Is(err, ErrNotPremium), errors.Is(err, ErrNoLogin), errors.Is(err, ErrAccountOnly):
		return core.ReasonAuth
	case errors.Is(err, ErrThreads):
		return core.ReasonLimit
	case errors.Is(err, ErrBusy):
		return core.ReasonUnavailable
	case errors.Is(err, hoster.ErrNoAnswer):
		return core.ReasonCaptcha
	}
	return core.ReasonUnknown
}
