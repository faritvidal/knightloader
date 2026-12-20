package upstore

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

// Status is what Upstore made of the stored login the last time it was
// asked.
type Status = ownlogin.Status

// spentBench keeps a login without traffic out of routing, so the next links
// go another way, until it is tried again.
const spentBench = time.Hour

// Backend downloads Upstore files on the stored premium login: it signs in
// on the website, keeps the session's cookies and hands the link a premium
// account gets to the engine.
type Backend struct {
	*ownlogin.Login
	*ownlogin.Tasks

	// Solve answers the picture captcha a sign-in may ask for. Nil answers
	// none, which leaves such a login turned down until the user signs in on
	// the website.
	Solve hoster.Solve

	client   *Client
	onUpdate func(taskID string, u core.Update)
	// inspectPause spaces the pages one Inspect reads, so a long paste does
	// not look like a crawler to the site.
	inspectPause time.Duration
}

func NewBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	b := &Backend{client: c, onUpdate: onUpdate, inspectPause: 500 * time.Millisecond}
	// Upstore has no second factor to send a code with.
	signIn := func(ctx context.Context, user, password, _ string) (string, ownlogin.Account, error) {
		return c.Login(ctx, user, password, b.ask(ctx))
	}
	b.Login = ownlogin.NewLogin(ownlogin.Signer{
		Login: signIn, Account: c.Account, Reason: reason, None: ErrNoLogin,
		Expired: func(err error) bool { return errors.Is(err, errSignedOut) },
	})
	b.Tasks = ownlogin.NewTasks(b.Login, eng, onUpdate, ownlogin.Config{Name: "Upstore", Unlock: b.unlock})
	return b
}

// ask answers the captchas of a sign-in through Solve, nil without one.
func (b *Backend) ask(ctx context.Context) func(hoster.Captcha) (string, error) {
	if b.Solve == nil {
		return nil
	}
	return func(c hoster.Captcha) (string, error) { return hoster.AskAlone(ctx, b.Solve, c) }
}

// unlock reads the file's page and asks for the link on the session, signing
// in afresh once when Upstore has forgotten it.
func (b *Backend) unlock(ctx context.Context, taskID, link string, _ func(time.Duration) error) (string, int64, error) {
	id := fileIDOf(link)
	if id == "" {
		return "", 0, fmt.Errorf("upstore: %s is not a link to a file", link)
	}
	f, err := b.client.File(ctx, id)
	if err != nil {
		return "", 0, err
	}
	if f.Name != "" {
		b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: f.Name, Size: f.Size})
	}
	for fresh := false; ; fresh = true {
		s, err := b.Session(ctx, fresh)
		if err != nil {
			return "", 0, err
		}
		if !s.Account.Premium {
			return "", 0, ErrNotPremium
		}
		if s.Account.TrafficKnown && s.Account.TrafficLeft <= 0 {
			b.Bench(spentBench)
			return "", 0, ErrTraffic
		}
		direct, err := b.client.PremiumLink(ctx, s.Token, id)
		switch {
		case errors.Is(err, errSignedOut) && !fresh:
			continue
		case errors.Is(err, ErrTraffic):
			b.Bench(spentBench)
		}
		return direct, f.Size, err
	}
}

// reason is the cause a failed download is reported with.
func reason(err error) core.Reason {
	var refused *LoginError
	switch {
	case errors.Is(err, ErrGone):
		return core.ReasonGone
	case errors.As(err, &refused), errors.Is(err, ErrNotPremium), errors.Is(err, ErrNoLogin), errors.Is(err, ErrPremiumOnly):
		return core.ReasonAuth
	case errors.Is(err, ErrTraffic):
		return core.ReasonLimit
	case errors.Is(err, ErrBusy), errors.Is(err, errSignedOut):
		return core.ReasonUnavailable
	}
	return core.ReasonUnknown
}
