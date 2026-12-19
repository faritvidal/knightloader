package turbobit

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/bytesize"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// Downloader is the byte-transfer backend the download link is handed to.
type Downloader = ownlogin.Downloader

// Status is what the site made of the stored login the last time it was
// asked.
type Status = ownlogin.Status

const (
	// loginWait is how long a download waits when the site turns sign-ins
	// away for a while.
	loginWait = 5 * time.Minute
	// spentBench keeps a login without traffic out of routing, so the next
	// links go another way, until it is tried again, when the site names no
	// end to the wait.
	spentBench = time.Hour
)

// Backend downloads the files of one site on the stored premium login: it asks
// the site for the download link, as the file page does for a premium
// account, and hands it to the engine. The session is kept for as long as the
// site takes it, since the site asks for a captcha at sign-ins that come too
// often.
type Backend struct {
	*ownlogin.Login
	*ownlogin.Tasks

	// Solve answers a captcha a sign-in or a download asks for. Nil answers
	// none, which turns such a login or download down.
	Solve hoster.Solve

	host     Host
	client   *Client
	onUpdate func(taskID string, u core.Update)
	// inspectPause spaces the questions of one Inspect.
	inspectPause time.Duration

	mu sync.Mutex
	// ban is why the site held premium downloads back at the last reading,
	// "" for nothing.
	ban string
}

func NewBackend(h Host, c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	b := &Backend{host: h, client: c, onUpdate: onUpdate, inspectPause: time.Second}
	b.Login = ownlogin.NewLogin(ownlogin.Signer{
		// The site has no second factor to send a code with.
		Login: func(ctx context.Context, user, password, _ string) (string, Account, error) {
			token, acct, ban, err := c.Login(ctx, user, password, b.ask(ctx))
			b.noteBan(ban, err)
			return token, acct, b.named(err)
		},
		Account: func(ctx context.Context, token string) (Account, error) {
			acct, ban, err := c.Account(ctx, token)
			b.noteBan(ban, err)
			return acct, b.named(err)
		},
		Reason:  reason,
		Expired: func(err error) bool { return errors.Is(err, errSession) },
		None:    b.named(ErrNoLogin),
	})
	b.Tasks = ownlogin.NewTasks(b.Login, eng, onUpdate, ownlogin.Config{
		Name:   h.Name,
		Unlock: b.unlock,
		Busy:   ErrBusy, BusyWait: loginWait, MaxBusy: 1,
		BusyNote: h.Name + " turns sign-ins away for a while, next try in %s",
	})
	return b
}

// noteBan keeps the ban a reading of the account came with.
func (b *Backend) noteBan(ban string, err error) {
	if err != nil {
		return
	}
	b.mu.Lock()
	b.ban = ban
	b.mu.Unlock()
}

// named puts the site in front of err, so the two sites' errors tell which
// one answered.
func (b *Backend) named(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", b.host.Name, err)
}

// ask answers the captchas of a sign-in through Solve, nil without one.
func (b *Backend) ask(ctx context.Context) func(hoster.Captcha) (string, error) {
	if b.Solve == nil {
		return nil
	}
	return func(c hoster.Captcha) (string, error) { return hoster.AskAlone(ctx, b.Solve, c) }
}

// unlock asks the site for the file's download link on the session, after a
// captcha where the site asks for one.
func (b *Backend) unlock(ctx context.Context, taskID, link string, _ func(time.Duration) error) (string, int64, error) {
	norm, ok := b.host.Normalize(link)
	if !ok {
		return "", 0, fmt.Errorf("%s: %s is not a link to a file", b.host.Name, link)
	}
	id := b.host.fileIDOf(norm)
	for retried := false; ; retried = true {
		s, err := b.Session(ctx, retried)
		if err != nil {
			return "", 0, err
		}
		if !s.Account.Premium {
			return "", 0, b.named(ErrNotPremium)
		}
		b.mu.Lock()
		ban := b.ban
		b.mu.Unlock()
		if ban != "" {
			return "", 0, b.named(fmt.Errorf("%w (%s)", ErrDenied, ban))
		}
		if s.Account.TrafficKnown && s.Account.TrafficLeft <= 0 {
			b.spent(s.Account.QuotaReset)
			return "", 0, b.named(ErrTraffic)
		}
		info, err := b.client.info(ctx, b.client.hc, s.Token, id)
		if errors.Is(err, errSession) && !retried {
			continue
		}
		if err != nil {
			return "", 0, b.named(err)
		}
		size := int64(info.File.Size)
		b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: info.File.Name, Size: size})
		if !info.Premium {
			return "", 0, b.named(ErrNotPremium)
		}
		if s.Account.TrafficKnown && size > s.Account.TrafficLeft {
			return "", 0, b.named(fmt.Errorf("%w for this file, which is %s while %s are left", ErrTraffic,
				bytesize.Text(size), bytesize.Text(s.Account.TrafficLeft)))
		}
		links := info.Links
		if info.NeedCaptcha {
			c, index, err := b.client.captcha(ctx, b.client.hc, norm)
			if err != nil {
				return "", 0, b.named(err)
			}
			answer, err := b.Ask(ctx, taskID, b.host.Name, b.Solve, c)
			if err != nil {
				return "", 0, b.named(err)
			}
			if links, err = b.client.premiumCaptcha(ctx, s.Token, id, answer, index); err != nil {
				return "", 0, b.named(err)
			}
		}
		if len(links) == 0 {
			return "", 0, b.named(errors.New("the site answered without a download link"))
		}
		return links[0], size, nil
	}
}

// spent benches the login until reset, or for spentBench where the site named
// none.
func (b *Backend) spent(reset time.Time) {
	d := spentBench
	if until := time.Until(reset); until > 0 {
		d = until + time.Second
	}
	b.Bench(d)
}

// reason is the cause a failed download is reported with.
func reason(err error) core.Reason {
	var refused *LoginError
	var api *APIError
	switch {
	case errors.Is(err, ErrGone):
		return core.ReasonGone
	case errors.As(err, &refused), errors.Is(err, ErrNotPremium), errors.Is(err, ErrNoLogin), errors.Is(err, ErrPremiumOnly):
		return core.ReasonAuth
	case errors.Is(err, ErrTraffic), errors.Is(err, ErrDenied):
		return core.ReasonLimit
	case errors.Is(err, hoster.ErrNoAnswer), errors.Is(err, errCaptchaRefused):
		return core.ReasonCaptcha
	case errors.Is(err, ErrBusy), errors.Is(err, errSession), errors.Is(err, errExpired),
		errors.As(err, &api) && api.Status >= http.StatusInternalServerError:
		return core.ReasonUnavailable
	}
	return core.ReasonUnknown
}
