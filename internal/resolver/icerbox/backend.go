package icerbox

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/bytesize"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// Downloader is the byte-transfer backend the download link is handed to.
type Downloader = ownlogin.Downloader

// Status is what IcerBox made of the stored login the last time it was
// asked.
type Status = ownlogin.Status

// spentBench keeps a login without traffic out of routing, so the next links
// go another way, until it is tried again.
const spentBench = time.Hour

// Backend downloads IcerBox files on the stored premium login: it asks the
// API for a download ticket on the login's token and hands its link to the
// engine.
type Backend struct {
	*ownlogin.Login
	*ownlogin.Tasks

	// Solve answers a captcha the sign-in or a ticket asks for. Nil answers
	// none, which turns the login or the download down.
	Solve hoster.Solve

	client   *Client
	onUpdate func(taskID string, u core.Update)
}

func NewBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	b := &Backend{client: c, onUpdate: onUpdate}
	// The API has no second factor to send a code with.
	signIn := func(ctx context.Context, user, password, _ string) (string, ownlogin.Account, error) {
		return c.Login(ctx, user, password, b.ask(ctx))
	}
	b.Login = ownlogin.NewLogin(ownlogin.Signer{
		Login: signIn, Account: c.Account, Reason: reason, None: ErrNoLogin,
		Expired: func(err error) bool { return errors.Is(err, errExpired) },
	})
	b.Tasks = ownlogin.NewTasks(b.Login, eng, onUpdate, ownlogin.Config{Name: "IcerBox", Unlock: b.unlock})
	return b
}

// unlock reads the file's name and size, checks the traffic left and asks
// for the download ticket on the session.
func (b *Backend) unlock(ctx context.Context, taskID, link string, _ func(time.Duration) error) (string, int64, error) {
	norm, ok := Normalize(link)
	if !ok {
		return "", 0, fmt.Errorf("icerbox: %s is not a link to a file", link)
	}
	id := fileIDOf(norm)
	s, err := b.Session(ctx, false)
	if err != nil {
		return "", 0, err
	}
	if !s.Account.Premium {
		return "", 0, ErrNotPremium
	}
	files, err := b.client.Files(ctx, []string{id})
	if err != nil {
		return "", 0, err
	}
	f, ok := files[id]
	if !ok || !f.Active() {
		return "", 0, ErrGone
	}
	b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: f.Name, Size: f.Size})
	if s.Account.TrafficKnown && s.Account.TrafficLeft < f.Size {
		b.Bench(spentBench)
		return "", 0, fmt.Errorf("%w for this file, which is %s while %s are left", ErrTraffic,
			bytesize.Text(f.Size), bytesize.Text(max(s.Account.TrafficLeft, 0)))
	}
	direct, err := b.client.Link(ctx, s.Token, id, b.ask(ctx))
	return direct, f.Size, err
}

// ask answers a captcha through Solve, nil without one.
func (b *Backend) ask(ctx context.Context) Ask {
	if b.Solve == nil {
		return nil
	}
	return func(c hoster.Captcha) (string, error) { return hoster.AskAlone(ctx, b.Solve, c) }
}

// reason is the cause a failed download is reported with.
func reason(err error) core.Reason {
	var refused *LoginError
	var api *APIError
	switch {
	case errors.Is(err, ErrGone):
		return core.ReasonGone
	case errors.As(err, &refused), errors.Is(err, ErrNotPremium), errors.Is(err, ErrNoLogin), errors.Is(err, errExpired):
		return core.ReasonAuth
	case errors.Is(err, ErrTraffic):
		return core.ReasonLimit
	case errors.Is(err, hoster.ErrNoAnswer), errors.Is(err, errCaptchaRefused):
		return core.ReasonCaptcha
	case errors.As(err, &api) && api.Status == http.StatusTooManyRequests:
		return core.ReasonCaptcha
	case errors.As(err, &api) && api.Status >= http.StatusInternalServerError:
		return core.ReasonUnavailable
	}
	return core.ReasonUnknown
}
