package filefactory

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

// Status is what FileFactory made of the stored login the last time it was
// asked.
type Status = ownlogin.Status

// Backend downloads FileFactory files on the stored premium login: it reads
// the file page as the signed-in member, asks the download API for the link
// and hands it to the engine.
type Backend struct {
	*ownlogin.Login
	*ownlogin.Tasks

	client   *Client
	onUpdate func(taskID string, u core.Update)
	// inspectPause spaces the page reads of one Inspect, so a long paste
	// does not look like a crawler to the site.
	inspectPause time.Duration
}

func NewBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	b := &Backend{client: c, onUpdate: onUpdate, inspectPause: 500 * time.Millisecond}
	// The site has no second factor to send a code with.
	signIn := func(ctx context.Context, user, password, _ string) (string, ownlogin.Account, error) {
		return c.Login(ctx, user, password)
	}
	b.Login = ownlogin.NewLogin(ownlogin.Signer{
		Login: signIn, Account: c.Account, Reason: reason, None: ErrNoLogin,
		Expired: func(err error) bool { return errors.Is(err, errSession) },
	})
	b.Tasks = ownlogin.NewTasks(b.Login, eng, onUpdate, ownlogin.Config{
		Name: "FileFactory", Unlock: b.unlock, WaitNote: "Waiting for FileFactory: %s left",
	})
	return b
}

func (b *Backend) unlock(ctx context.Context, taskID, link string, delay func(time.Duration) error) (string, int64, error) {
	norm, ok := Normalize(link)
	if !ok {
		return "", 0, fmt.Errorf("filefactory: %s is not a link to a file", link)
	}
	id := fileIDOf(norm)
	for retried := false; ; retried = true {
		s, err := b.Session(ctx, retried)
		if err != nil {
			return "", 0, err
		}
		if !s.Account.Premium {
			return "", 0, ErrNotPremium
		}
		p, err := b.client.Page(ctx, id, s.Token)
		if err != nil {
			return "", 0, err
		}
		b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: p.Name, Size: p.Size})
		if !p.Premium && !retried {
			continue
		}
		direct, err := fetchLink(ctx, b.client, id, p, s.Token, true, delay)
		return direct, p.Size, err
	}
}

// fetchLink asks the download API for the link to the file id the page p
// was read for, sitting out a countdown it asks for first.
func fetchLink(ctx context.Context, c *Client, id string, p Page, session string, premium bool, delay func(time.Duration) error) (string, error) {
	switch {
	case p.PremiumOnly:
		return "", ErrPremiumOnly
	case p.Password:
		return "", ErrPassword
	case p.Token == "":
		return "", errors.New("filefactory: the file page holds no download token")
	}
	ticket := ""
	for range 3 {
		l, err := c.Initiate(ctx, id, p.Token, session, premium, ticket)
		if err != nil || l.URL != "" {
			return l.URL, err
		}
		if err := delay(l.Wait); err != nil {
			return "", err
		}
		ticket = l.Ticket
	}
	return "", errors.New("filefactory: the countdown keeps starting over")
}

// FreeBackend downloads FileFactory files for free the way the site does:
// the file page, the countdown the download API asks for, and the link.
type FreeBackend struct {
	*ownlogin.Free
	client *Client
}

func NewFreeBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *FreeBackend {
	b := &FreeBackend{client: c}
	b.Free = ownlogin.NewFree(eng, onUpdate, ownlogin.FreeConfig{Name: "FileFactory", Unlock: b.unlock, Reason: reason})
	return b
}

func (b *FreeBackend) unlock(ctx context.Context, _, link string, _ func(hoster.Captcha) (string, error), delay func(time.Duration) error) (string, error) {
	norm, ok := Normalize(link)
	if !ok {
		return "", fmt.Errorf("filefactory: %s is not a link to a file", link)
	}
	id := fileIDOf(norm)
	p, err := b.client.Page(ctx, id, "")
	if err != nil {
		return "", err
	}
	return fetchLink(ctx, b.client, id, p, "", false, delay)
}

// reason is the cause a failed download is reported with.
func reason(err error) core.Reason {
	var refused *LoginError
	var api *APIError
	var r *hoster.Refusal
	var w *hoster.WaitError
	switch {
	case errors.As(err, &r):
		return r.Reason
	case errors.As(err, &w):
		return w.Reason
	case errors.As(err, &refused), errors.Is(err, ErrNotPremium), errors.Is(err, ErrNoLogin),
		errors.Is(err, ErrPremiumOnly), errors.Is(err, ErrPassword):
		return core.ReasonAuth
	case errors.Is(err, errSession), errors.As(err, &api) && api.HTTP >= http.StatusInternalServerError:
		return core.ReasonUnavailable
	}
	return core.ReasonUnknown
}
