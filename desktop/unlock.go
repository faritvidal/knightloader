package main

import (
	"bufio"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/junkerderprovinz/knightloader/internal/api"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
)

// unlockedFlag follows afterFlag when the program before unlocked the data
// folder and writes the key to this one's standard input.
const unlockedFlag = "--unlocked"

// Wails binds its services before it runs, and they all need the app, which
// needs the key. So a start on a folder with a master password only asks for
// the password, then starts the program again and hands it the key through a
// pipe, which nothing but the two processes can read.

// askForPassword shows the window with the unlock screen alone, and starts
// the program again with the key once the right password is entered.
func askForPassword(wails *application.App, assets *lateHandler, dataDir string) {
	var handed atomic.Pointer[appkey.Key]
	assets.Handler = api.LockedHandler(masterkey.AtStart(dataDir, func(k *appkey.Key) {
		if handed.CompareAndSwap(nil, k) {
			// After the answer has left, so the page does not report a failure.
			time.AfterFunc(200*time.Millisecond, wails.Quit)
		}
	}))
	window := wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "KnightLoader",
		Width:            1100,
		Height:           780,
		MinWidth:         784,
		MinHeight:        480,
		Frameless:        runtime.GOOS != "darwin",
		BackgroundColour: application.NewRGB(22, 22, 22),
		URL:              startURL(installerLanguage()),
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { wails.Quit() })
	if err := wails.Run(); err != nil {
		log.Fatal(err)
	}
	if k := handed.Load(); k != nil {
		if err := startUnlocked(k); err != nil {
			log.Printf("master password: could not start with the unlocked key: %v", err)
		}
	}
}

// startUnlocked starts the program again with key on its standard input.
func startUnlocked(key *appkey.Key) error {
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
	_, err = io.WriteString(in, key.Hex()+"\n")
	return errors.Join(err, in.Close())
}

// readHandedKey reads the key the program before wrote to r, and takes it
// only if it is the one dataDir wraps.
func readHandedKey(r io.Reader, dataDir string) (*appkey.Key, error) {
	line, err := bufio.NewReader(io.LimitReader(r, 128)).ReadString('\n')
	if err != nil {
		return nil, errors.New("no key came with the start")
	}
	key, err := appkey.Parse(strings.TrimSpace(line))
	if err != nil {
		return nil, err
	}
	if !masterkey.Belongs(dataDir, key) {
		return nil, errors.New("the key that came with the start is not this data folder's")
	}
	return key, nil
}

// masterLockEvent tells every page that the window locked or unlocked.
const masterLockEvent = "masterLock"
