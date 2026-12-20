package yetishare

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

// maxSteps is how many pages a download goes through before it gives up on a
// site that keeps answering with another one.
const maxSteps = 6

// answerLife is how long a captcha's answer is sure to be taken. A countdown
// longer than that on the captcha's own page is sat out mostly before the
// captcha is asked, so the answer is still fresh when the form goes in.
const answerLife = 100 * time.Second

var (
	// ErrNotPremium is a login the site holds no premium for.
	ErrNotPremium = errors.New("the login has no premium")
	// ErrCaptchaRefused is the site turning a captcha's answer down.
	ErrCaptchaRefused = errors.New("the site turned the captcha's answer down")
	errTooManySteps   = errors.New("the site kept answering with another page and never with the download")
)

// Backend downloads a site's files on the stored premium login: it reads the
// file page as the signed-in member and hands the link it leads to to the
// engine.
type Backend struct {
	*ownlogin.Login
	*ownlogin.Tasks

	// Solve answers a captcha the sign-in or a page asks for. Nil answers
	// none.
	Solve hoster.Solve

	client   *Client
	onUpdate func(taskID string, u core.Update)
	// inspectPause spaces the page reads of one Inspect, so a long paste
	// does not look like a crawler to the site.
	inspectPause time.Duration
}

func NewBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	b := &Backend{client: c, onUpdate: onUpdate, inspectPause: 500 * time.Millisecond}
	name := c.site.Name
	// The script has no second factor to send a code with.
	signIn := func(ctx context.Context, user, password, _ string) (string, ownlogin.Account, error) {
		s, acct, err := c.SignIn(ctx, user, password, b.ask(ctx))
		if err != nil {
			return "", ownlogin.Account{}, err
		}
		return s.Cookies(), acct, nil
	}
	account := func(ctx context.Context, token string) (ownlogin.Account, error) {
		return c.Account(ctx, c.Resume(token))
	}
	b.Login = ownlogin.NewLogin(ownlogin.Signer{
		Login: signIn, Account: account, Reason: reason, None: fmt.Errorf("%w for %s", ErrNoLogin, name),
		Expired: func(err error) bool { return errors.Is(err, errSignedOut) },
	})
	b.Tasks = ownlogin.NewTasks(b.Login, eng, onUpdate, ownlogin.Config{
		Name: name, Unlock: b.unlock, WaitNote: "Waiting for " + name + ": %s left", MaxConns: c.site.PremiumConns,
	})
	return b
}

// Client is the page client of the backend.
func (b *Backend) Client() *Client { return b.client }

// unlock follows the file page on the session to the download link. A
// session the site has ended is signed in afresh once.
func (b *Backend) unlock(ctx context.Context, taskID, link string, delay func(time.Duration) error) (string, int64, error) {
	for fresh := false; ; fresh = true {
		s, err := b.Session(ctx, fresh)
		if err != nil {
			return "", 0, err
		}
		if !s.Account.Premium {
			return "", 0, ErrNotPremium
		}
		var size int64
		direct, err := b.client.fetch(ctx, b.client.Resume(s.Token), link, b.ask(ctx), delay, func(p *Page) {
			size = p.Size
			b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: p.Name, Size: p.Size})
		})
		if errors.Is(err, errSignedOut) && !fresh {
			continue
		}
		return direct, size, err
	}
}

// ask answers a captcha through Solve, outside any one download's note.
func (b *Backend) ask(ctx context.Context) func(hoster.Captcha) (string, error) {
	return func(c hoster.Captcha) (string, error) { return hoster.AskAlone(ctx, b.Solve, c) }
}

// FreeBackend downloads a site's files for free the way a browser does: the
// file page, its countdown, the captcha and the download link.
type FreeBackend struct {
	*ownlogin.Free
	client *Client
}

func NewFreeBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *FreeBackend {
	b := &FreeBackend{client: c}
	b.Free = ownlogin.NewFree(eng, onUpdate, ownlogin.FreeConfig{
		Name: c.site.Name, Reason: reason, Refused: ErrCaptchaRefused,
		Unlock: func(ctx context.Context, taskID, link string, ask func(hoster.Captcha) (string, error), delay func(time.Duration) error) (string, error) {
			return c.fetch(ctx, c.NewSession(), link, ask, delay, func(p *Page) {
				onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: p.Name, Size: p.Size})
			})
		},
	})
	return b
}

// fetch follows link in s from the file page to the download link, sitting
// out each countdown with delay and having ask answer each captcha. named
// hears the file page once it gives the file's name.
func (c *Client) fetch(ctx context.Context, s *Session, link string, ask func(hoster.Captcha) (string, error), delay func(time.Duration) error, named func(*Page)) (string, error) {
	p, err := c.Open(ctx, s, link)
	if err != nil {
		return "", err
	}
	if p.Name != "" {
		named(p)
	}
	for step := 0; ; step++ {
		switch {
		case p.Direct != "":
			return p.Direct, nil
		case step == maxSteps:
			return "", errors.New(c.site.Name + ": " + errTooManySteps.Error())
		}
		answer, err := pass(p, ask, delay)
		if err != nil {
			return "", err
		}
		asked := p.Captcha != nil
		if p, err = p.Next(ctx, answer); err != nil {
			return "", err
		}
		// The site answers a wrong captcha with its form again.
		if asked && p.Captcha != nil {
			return "", ErrCaptchaRefused
		}
	}
}

// pass sits out the page's countdown and answers its captcha. The time the
// captcha takes counts towards the countdown, as in a browser.
func pass(p *Page, ask func(hoster.Captcha) (string, error), delay func(time.Duration) error) (string, error) {
	if p.Captcha == nil {
		return "", sitOut(p.Countdown, delay)
	}
	if err := sitOut(p.Countdown-answerLife, delay); err != nil {
		return "", err
	}
	start := time.Now()
	answer, err := ask(*p.Captcha)
	if err != nil {
		return "", err
	}
	return answer, sitOut(min(p.Countdown, answerLife)-time.Since(start), delay)
}

func sitOut(d time.Duration, delay func(time.Duration) error) error {
	if d > 0 {
		return delay(d)
	}
	return nil
}

// reason is the cause a failed download is reported with.
func reason(err error) core.Reason {
	var refused *ownlogin.LoginError
	var refusal *hoster.Refusal
	var pause *ownlogin.PauseError
	switch {
	case errors.As(err, &refusal):
		return refusal.Reason
	case errors.As(err, &pause):
		return core.ReasonLimit
	case errors.As(err, &refused), errors.Is(err, ErrNotPremium), errors.Is(err, ErrNoLogin), errors.Is(err, errSignedOut):
		return core.ReasonAuth
	case errors.Is(err, hoster.ErrNoAnswer), errors.Is(err, ErrCaptchaRefused):
		return core.ReasonCaptcha
	}
	return core.ReasonUnknown
}
