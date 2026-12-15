package app

// Dropped files that are not link lists: a .torrent, an encrypted container
// and an .nzb. Each goes where an upload of the same file would.

import (
	"errors"
	"log"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/container"
	"github.com/junkerderprovinz/knightloader/internal/linkscan"
	"github.com/junkerderprovinz/knightloader/internal/resolver/torrent"
	"github.com/junkerderprovinz/knightloader/internal/usenet"
	"github.com/junkerderprovinz/knightloader/internal/watch"
)

// errNothingInNZB is a file named .nzb that is neither an NZB nor a link list.
var errNothingInNZB = errors.New("this file is neither an .nzb nor a list of links")

// checkWatchJob refuses a dropped file this instance cannot open before the
// file is retired, so it stays in the folder and the log says why.
func (a *App) checkWatchJob(j watch.Job) error {
	f := j.File
	if f == nil {
		return nil
	}
	switch strings.ToLower(filepath.Ext(f.Name)) {
	case ".torrent":
		_, _, err := torrent.ParseUpload(f.Data)
		return err
	case ".nzb":
		if usenet.IsNZB(f.Data) {
			if _, ok := a.UsenetService(); !ok {
				return ErrNZBNeedsUsenet
			}
			return nil
		}
		if len(linkscan.Extract(string(f.Data))) == 0 {
			return errNothingInNZB
		}
		return nil
	}
	// Whether a DLC opens is only known once the service has answered, and
	// that request belongs to staging, so a build with the key takes it.
	if container.CanOpenDLC() && container.Detect(f.Name, f.Data) == container.KindDLC && container.ValidateDLC(f.Data) == nil {
		return nil
	}
	_, err := container.Open(a.ctx, f.Name, f.Data)
	return err
}

// stageWatchFile hands a dropped file to whatever opens it. checkWatchJob has
// already said yes, so a failure here is one that could not be foreseen, and
// it is logged beside the other links that did not make it.
func (a *App) stageWatchFile(f *watch.File, pkg string) {
	switch strings.ToLower(filepath.Ext(f.Name)) {
	case ".torrent":
		md, uri, err := torrent.ParseUpload(f.Data)
		if err != nil {
			a.watchFileFailed(f, "torrent", err)
			return
		}
		// All of its files, since nobody is at the collector to pick. AddTorrent
		// asks auto-confirm itself.
		_, _ = a.AddTorrent(uri, md.Files, pkg, OriginWatch)
	case ".nzb":
		if usenet.IsNZB(f.Data) {
			if _, err := a.AddNZB(NZB{Name: pkg, Data: f.Data, Origin: OriginWatch}); err != nil {
				a.watchFileFailed(f, "nzb", err)
			}
			return
		}
		a.stageWatchJob(watch.Job{URLs: linkscan.Extract(string(f.Data)), Package: pkg})
	default:
		c, err := container.Read(a.ctx, f.Name, f.Data)
		if err != nil {
			// A shutdown leaves the file parked for the next start (see
			// onWatchIntake), so it has not failed.
			if a.ctx.Err() == nil {
				a.watchFileFailed(f, "container", err)
			}
			return
		}
		if k := container.Detect(f.Name, f.Data); k != container.KindText {
			log.Printf("dropped container %q: opened here as %s, %d links", f.Name, k, len(c.Links))
		}
		if c.Files != nil {
			a.AddDLCLinks(c, pkg, OriginWatch)
			return
		}
		a.stageWatchJob(watch.Job{URLs: c.Links, Package: pkg})
	}
}

func (a *App) watchFileFailed(f *watch.File, kind string, err error) {
	log.Printf("dropped file %q: %v", f.Name, err)
	a.recordSkippedReason(f.Name, kind, err.Error())
}
