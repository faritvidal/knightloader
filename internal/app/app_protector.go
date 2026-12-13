package app

import (
	"context"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/captcha"
	"github.com/junkerderprovinz/knightloader/internal/container"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/protector"
)

// protectorBudget bounds one protected page, captcha and password prompts
// included, each of which may wait minutes for a person.
const protectorBudget = 15 * time.Minute

// protectorAsker puts a protector's captchas and folder passwords in front of
// the captcha prompts, and the captchas in front of the paid solvers as well.
type protectorAsker struct{ a *App }

func (p protectorAsker) Captcha(ctx context.Context, host string, c hoster.Captcha) (string, error) {
	return p.a.askCaptcha(ctx, host, "", c)
}

func (p protectorAsker) Password(ctx context.Context, host, title string, wrong bool) (string, error) {
	p.a.ensureCaptchaPoller()
	return p.a.captchaStateFor().asks.Ask(ctx, captcha.Challenge{
		Host:    host,
		Kind:    captcha.KindPassword,
		Payload: &captcha.PasswordPayload{Folder: title, Wrong: wrong},
	})
}

// protector returns the opener for Filecrypt and Keeplinks pages, which
// tries the archive passwords the user keeps before it asks for one.
func (a *App) protector() *protector.Opener {
	a.protectorOnce.Do(func() {
		o := protector.New(protectorAsker{a})
		o.Passwords = func() []string { return slices.Clone(a.Settings.Get().ArchivePasswords) }
		if container.CanOpenDLC() {
			o.OpenDLC = container.OpenDLC
		}
		a.protectors = o
	})
	return a.protectors
}

// openProtected opens a Filecrypt or Keeplinks page in the background, since
// a captcha on it can wait minutes for an answer, and stages the links behind
// it as a paste of them would be. A page it cannot read goes to the
// JDownloader backend when one is set up.
func (a *App) openProtected(u, pkg, password string) {
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(a.ctx, protectorBudget)
		defer cancel()
		done := a.startActivityRun(ActivityCrawl, cancel)
		f, err := a.protector().Open(ctx, u, password)
		done()
		if err == nil {
			if pkg == "" {
				pkg = f.Title
			}
			var passwords []string
			if f.Password != "" {
				passwords = []string{f.Password}
			}
			created := a.AddLinksWithPasswords(f.Links, pkg, passwords, OriginCrawl)
			log.Printf("%s: opened, %d links, %d staged", core.RedactURL(u), len(f.Links), len(created))
			return
		}
		if a.ctx.Err() != nil {
			return
		}
		log.Printf("%s: %v", core.RedactURL(u), err)
		if errors.Is(err, protector.ErrHandOver) && a.ContainerBackendConfigured() {
			if jdErr := a.HandContainerToJD(u, u, pkg); jdErr == nil {
				return
			}
		}
		code, reason := protectorRefusal(err)
		a.recordSkippedCode(u, "protector", code, map[string]string{"host": protector.Host(u)}, reason)
	})
}

// protectorRefusal is the code and the English sentence the list of links
// that were not added shows for err.
func protectorRefusal(err error) (code, reason string) {
	switch {
	case errors.Is(err, protector.ErrOffline):
		return "protectorOffline", "the folder is gone"
	case errors.Is(err, protector.ErrPassword):
		return "protectorPassword", "no password opened the folder"
	case errors.Is(err, protector.ErrCaptcha), errors.Is(err, context.DeadlineExceeded):
		return "protectorCaptcha", "the captcha was not answered"
	case errors.Is(err, protector.ErrEmpty):
		return "protectorEmpty", "the folder holds no links"
	}
	return "protectorUnreadable", "KnightLoader cannot read this page, and no JDownloader backend is set up to open it"
}
