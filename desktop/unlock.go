package main

import (
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/junkerderprovinz/knightloader/internal/api"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
)

// unlockedFlag follows afterFlag when the program before unlocked the data
// folder and writes a handover to this one's standard input.
const unlockedFlag = "--unlocked"

// Wails binds its services before it runs, and they all need the app, which
// needs the key. So a start on a locked folder only asks for the password, then
// starts the program again. That one opens the key by itself, and hears through
// a pipe, which nothing but the two processes can read, that the password was
// typed a moment ago.

// askForPassword shows the window with the unlock screen alone, and starts
// the program again once the right password is entered.
func askForPassword(wails *application.App, assets *lateHandler, box *lockbox.Box) {
	var typed atomic.Pointer[string]
	assets.Handler = api.LockedHandler(box.Unlock, func(secret string) {
		if typed.CompareAndSwap(nil, &secret) {
			// After the answer has left, so the page does not report a failure.
			time.AfterFunc(200*time.Millisecond, wails.Quit)
		}
	})
	systemFrame := systemDecorates()
	window := wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "KnightLoader",
		Width:            1100,
		Height:           780,
		MinWidth:         784,
		MinHeight:        480,
		Frameless:        runtime.GOOS != "darwin" && !systemFrame,
		BackgroundColour: application.NewRGB(22, 22, 22),
		URL:              startURL(installerLanguage(), systemFrame),
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { wails.Quit() })
	prepareWindows(desktopID())
	if err := wails.Run(); err != nil {
		log.Fatal(err)
	}
	if secret := typed.Load(); secret != nil {
		if err := startUnlocked(newHandover(box.Key(), *secret, time.Now())); err != nil {
			log.Printf("desktop password: could not start with the unlocked data: %v", err)
		}
	}
}

// handover is what the program that asked for the password tells the one it
// starts: what was typed, and the time under a MAC only the opened key makes.
type handover struct {
	At     int64  `json:"at"`
	Proof  []byte `json:"proof"`
	Secret string `json:"secret"`
}

// handoverLife is how long a handover counts, which leaves the program before
// time to end and this one to start.
const handoverLife = 2 * time.Minute

func newHandover(key *appkey.Key, secret string, now time.Time) handover {
	at := now.Unix()
	return handover{At: at, Proof: handoverProof(key, at), Secret: secret}
}

func handoverProof(key *appkey.Key, at int64) []byte {
	return key.MAC("desktop handover", strconv.AppendInt(nil, at, 10))
}

// startUnlocked starts the program again with h on its standard input.
func startUnlocked(h handover) error {
	exe, err := restartTarget()
	if err != nil {
		return err
	}
	c := exec.Command(exe, afterFlag, strconv.Itoa(os.Getpid()), unlockedFlag)
	in, err := c.StdinPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	return errors.Join(json.NewEncoder(in).Encode(h), in.Close())
}

// readHandover reads what the program before wrote to r, and takes it only
// from one that opened this folder's key a moment ago.
func readHandover(r io.Reader, box *lockbox.Box, now time.Time) (handover, error) {
	var h handover
	if err := json.NewDecoder(io.LimitReader(r, 8<<10)).Decode(&h); err != nil {
		return handover{}, errors.New("nothing came with the start")
	}
	key := box.Key()
	if key == nil || !hmac.Equal(h.Proof, handoverProof(key, h.At)) {
		return handover{}, errors.New("the start was not for this data folder")
	}
	if now.Sub(time.Unix(h.At, 0)).Abs() > handoverLife {
		return handover{}, errors.New("the password was typed too long ago")
	}
	return h, nil
}

// masterLockEvent tells every page that the window locked or unlocked.
const masterLockEvent = "masterLock"
