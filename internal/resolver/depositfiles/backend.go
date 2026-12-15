package depositfiles

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// Downloader is the byte-transfer backend the download link is handed to.
type Downloader = ownlogin.Downloader

// Status is what DepositFiles made of the stored login the last time it was
// asked.
type Status = ownlogin.Status

// tokenAge is how long a token is used before signing in afresh, as
// JDownloader's plugin refreshes it. Signing in more often makes the API ask
// for a captcha.
const tokenAge = 5 * time.Hour

// Backend downloads DepositFiles files on the stored gold login: it asks the
// API for the download link on the login's token and hands it to the
// engine.
type Backend struct {
	*ownlogin.Login
	*ownlogin.Tasks

	// Solve answers a captcha the sign-in asks for. Nil answers none, which
	// turns the login down.
	Solve hoster.Solve

	client *Client
}

func NewBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	b := &Backend{client: c}
	// The API has no second factor to send a code with.
	signIn := func(ctx context.Context, user, password, _ string) (string, ownlogin.Account, error) {
		return c.Login(ctx, user, password, b.ask(ctx))
	}
	b.Login = ownlogin.NewLogin(ownlogin.Signer{
		Login: signIn, Account: c.Account, Reason: reason, None: ErrNoLogin, Age: tokenAge,
		Expired: func(err error) bool { return errors.Is(err, errExpired) },
	})
	b.Tasks = ownlogin.NewTasks(b.Login, eng, onUpdate, ownlogin.Config{Name: "DepositFiles", Unlock: b.unlock})
	return b
}

// unlock asks the API for the file's download link on the session. A token
// the API has dropped is signed in afresh once.
func (b *Backend) unlock(ctx context.Context, _, link string, _ func(time.Duration) error) (string, int64, error) {
	norm, ok := Normalize(link)
	if !ok {
		return "", 0, fmt.Errorf("depositfiles: %s is not a link to a file", link)
	}
	id := fileIDOf(norm)
	for fresh := false; ; fresh = true {
		s, err := b.Session(ctx, fresh)
		if err != nil {
			return "", 0, err
		}
		if !s.Account.Premium {
			return "", 0, ErrNotPremium
		}
		direct, err := b.client.Link(ctx, s.Token, id)
		if errors.Is(err, errExpired) && !fresh {
			continue
		}
		return direct, 0, err
	}
}

// ask answers the sign-in's captcha through Solve, nil without one.
func (b *Backend) ask(ctx context.Context) Ask {
	if b.Solve == nil {
		return nil
	}
	return func(c hoster.Captcha) (string, error) { return hoster.AskAlone(ctx, b.Solve, c) }
}

// reason is the cause a failed download is reported with.
func reason(err error) core.Reason {
	var refused *LoginError
	var refusal *hoster.Refusal
	var api *APIError
	switch {
	case errors.As(err, &refusal):
		return refusal.Reason
	case errors.As(err, &refused), errors.Is(err, ErrNotPremium), errors.Is(err, ErrNoLogin), errors.Is(err, errExpired):
		return core.ReasonAuth
	case errors.Is(err, ErrPassword):
		return core.ReasonUnsupported
	case errors.Is(err, hoster.ErrNoAnswer), errors.Is(err, errCaptchaRefused):
		return core.ReasonCaptcha
	case errors.As(err, &api) && api.Status >= http.StatusInternalServerError:
		return core.ReasonUnavailable
	}
	return core.ReasonUnknown
}
