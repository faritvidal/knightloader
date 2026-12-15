package webshare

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

// Status is what Webshare made of the stored login the last time it was
// asked.
type Status = ownlogin.Status

// Backend downloads Webshare files on the stored VIP login: it asks the API
// for the download link on the login's session and hands it to the engine.
type Backend struct {
	*ownlogin.Login
	*ownlogin.Tasks

	client   *Client
	onUpdate func(taskID string, u core.Update)
	// inspectPause spaces the questions of one Inspect, which the API takes
	// one file at a time.
	inspectPause time.Duration
}

func NewBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	b := &Backend{client: c, onUpdate: onUpdate, inspectPause: 300 * time.Millisecond}
	// The API has no second factor to send a code with.
	signIn := func(ctx context.Context, user, password, _ string) (string, ownlogin.Account, error) {
		return c.Login(ctx, user, password)
	}
	b.Login = ownlogin.NewLogin(ownlogin.Signer{
		Login: signIn, Account: c.Account, Reason: reason, None: ErrNoLogin,
		Expired: func(err error) bool { return errors.Is(err, errExpired) },
	})
	b.Tasks = ownlogin.NewTasks(b.Login, eng, onUpdate, ownlogin.Config{Name: "Webshare", Unlock: b.unlock})
	return b
}

// unlock asks the API for the file and then for its link on the session.
func (b *Backend) unlock(ctx context.Context, taskID, link string, _ func(time.Duration) error) (string, int64, error) {
	norm, ok := Normalize(link)
	if !ok {
		return "", 0, fmt.Errorf("webshare: %s is not a link to a file", link)
	}
	id := fileIDOf(norm)
	f, err := b.client.FileInfo(ctx, id)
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
	direct, err := b.client.Link(ctx, id, s.Token)
	return direct, f.Size, err
}

// reason is the cause a failed download is reported with.
func reason(err error) core.Reason {
	var refused *LoginError
	var refusal *hoster.Refusal
	switch {
	case errors.As(err, &refusal):
		return refusal.Reason
	case errors.As(err, &refused), errors.Is(err, ErrNotPremium), errors.Is(err, ErrNoLogin), errors.Is(err, errExpired):
		return core.ReasonAuth
	case errors.Is(err, ErrBusy):
		return core.ReasonUnavailable
	}
	return core.ReasonUnknown
}

// FreeBackend downloads Webshare files for free through the same API, which
// hands a link without a session to anybody.
type FreeBackend struct {
	*ownlogin.Free
	client *Client
}

func NewFreeBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *FreeBackend {
	b := &FreeBackend{client: c}
	b.Free = ownlogin.NewFree(eng, onUpdate, ownlogin.FreeConfig{Name: "Webshare", Unlock: b.unlock, Reason: reason})
	return b
}

func (b *FreeBackend) unlock(ctx context.Context, _, link string, _ func(hoster.Captcha) (string, error), _ func(time.Duration) error) (string, error) {
	norm, ok := Normalize(link)
	if !ok {
		return "", fmt.Errorf("webshare: %s is not a link to a file", link)
	}
	return b.client.Link(ctx, fileIDOf(norm), "")
}
